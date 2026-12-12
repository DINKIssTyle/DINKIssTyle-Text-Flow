package phonon

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func (s *Service) install(ctx context.Context, model Model, token string) error {
	// Check this model's gated access separately from whoami authentication.
	if err := s.checkAccess(ctx, modelURL(model, "config.json"), token, http.MethodHead, false); err != nil {
		return err
	}
	if !regularFile(s.runtimePath(), 0) {
		if err := s.installRuntime(ctx, model.Code); err != nil {
			return err
		}
	}
	dir := modelDirectory(s.root, model)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("storage_error")
	}
	var total, completed int64
	for _, file := range model.Files {
		total += file.Size
	}
	for _, file := range model.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		dest := filepath.Join(dir, file.Name)
		if regularFile(dest, file.Size) {
			completed += file.Size
			continue
		}
		if err := s.download(ctx, modelURL(model, file.Name), token, dest, file, func(n int64) {
			s.progress(model.Code, file.Name, 5+95*float64(completed+n)/float64(total))
		}); err != nil {
			return err
		}
		completed += file.Size
	}
	return nil
}

// download publishes only a full file whose size and upstream manifest hash
// agree. Errors never contain requests, headers, tokens, or response bodies.
func (s *Service) download(ctx context.Context, url, token, dest string, file modelFile, progress func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.New("network_error")
	}
	req.Header.Set("Accept-Encoding", "identity")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("network_error")
	}
	defer response.Body.Close()
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return errors.New("model_access_denied")
	}
	if response.StatusCode == 429 {
		return errors.New("rate_limited")
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("server_error (%d)", response.StatusCode)
	}
	if response.ContentLength > 0 && response.ContentLength != file.Size {
		return errors.New("file_size_mismatch")
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".phonon-*.partial")
	if err != nil {
		return errors.New("storage_error")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	var digest hash.Hash
	var expected string
	if file.SHA256 != "" {
		digest, expected = sha256.New(), file.SHA256
	} else {
		digest, expected = sha1.New(), file.GitBlob
		fmt.Fprintf(digest, "blob %d\x00", file.Size)
	}
	count := &progressWriter{update: progress}
	written, err := io.Copy(io.MultiWriter(tmp, digest, count), io.LimitReader(response.Body, file.Size+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("download_incomplete")
	}
	if written != file.Size {
		return errors.New("file_size_mismatch")
	}
	if hex.EncodeToString(digest.Sum(nil)) != expected {
		return errors.New("file_checksum_mismatch")
	}
	if err := tmp.Sync(); err != nil {
		return errors.New("storage_error")
	}
	if err := tmp.Close(); err != nil {
		return errors.New("storage_error")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// An existing invalid file may be replaced, including on Windows.
	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		return errors.New("storage_error")
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return errors.New("storage_error")
	}
	return nil
}

type progressWriter struct {
	n      int64
	update func(int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	if w.update != nil {
		w.update(w.n)
	}
	return len(p), nil
}

func (s *Service) installRuntime(ctx context.Context, code string) error {
	asset, ok := assetFor(runtime.GOOS, runtime.GOARCH)
	if !ok {
		return errors.New("unsupported_platform")
	}
	dir := filepath.Dir(s.runtimePath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("storage_error")
	}
	archive := filepath.Join(dir, asset.Name)
	defer os.Remove(archive)
	url := "https://github.com/gradium-ai/xn-ptts/releases/download/v" + Version + "/" + asset.Name
	if err := s.download(ctx, url, "", archive, modelFile{Size: asset.Size, SHA256: asset.SHA256}, func(n int64) {
		s.progress(code, "ptts "+Version, 5*float64(n)/float64(asset.Size))
	}); err != nil {
		return err
	}
	if err := extractRuntime(archive, s.runtimePath()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = os.Remove(s.runtimePath())
		return err
	}
	return nil
}

// Extract only the executable, never archive paths, links, or executable modes.
func extractRuntime(archive, dest string) error {
	const maxBinary = 150 << 20
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".ptts-*.partial")
	if err != nil {
		return errors.New("storage_error")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	found := false
	copyBinary := func(reader io.Reader, size int64) error {
		if found || size <= 0 || size > maxBinary {
			return errors.New("runtime_archive_invalid")
		}
		found = true
		n, err := io.Copy(tmp, io.LimitReader(reader, maxBinary+1))
		if err != nil || n != size {
			return errors.New("runtime_archive_invalid")
		}
		return nil
	}
	if strings.HasSuffix(archive, ".zip") {
		zr, err := zip.OpenReader(archive)
		if err != nil {
			return errors.New("runtime_archive_invalid")
		}
		defer zr.Close()
		for _, file := range zr.File {
			if filepath.Base(file.Name) != filepath.Base(dest) {
				continue
			}
			if !file.Mode().IsRegular() {
				return errors.New("runtime_archive_invalid")
			}
			r, err := file.Open()
			if err != nil {
				return errors.New("runtime_archive_invalid")
			}
			err = copyBinary(r, int64(file.UncompressedSize64))
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		f, err := os.Open(archive)
		if err != nil {
			return errors.New("runtime_archive_invalid")
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return errors.New("runtime_archive_invalid")
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return errors.New("runtime_archive_invalid")
			}
			if filepath.Base(h.Name) != filepath.Base(dest) {
				continue
			}
			if h.Typeflag != tar.TypeReg {
				return errors.New("runtime_archive_invalid")
			}
			if err := copyBinary(tr, h.Size); err != nil {
				return err
			}
		}
	}
	if !found {
		return errors.New("runtime_archive_invalid")
	}
	if err := tmp.Chmod(0o700); err != nil {
		return errors.New("storage_error")
	}
	if err := tmp.Close(); err != nil {
		return errors.New("storage_error")
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return errors.New("storage_error")
	}
	return nil
}
