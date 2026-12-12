package phonon

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTokenIsEphemeralAndModelAccessIsSeparate(t *testing.T) {
	s := New(t.TempDir())
	s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing authentication")
		}
		code := 200
		if r.Method == http.MethodHead {
			code = 403
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	s.OpenInstaller()
	if err := s.VerifyToken("test-secret"); err != nil {
		t.Fatal(err)
	}
	if !s.Status().TokenVerified {
		t.Fatal("identity not verified")
	}
	model, _ := findModel("ko")
	if err := s.install(context.Background(), model, "test-secret"); err == nil || err.Error() != "model_access_denied" {
		t.Fatalf("model access: %v", err)
	}
	s.CloseInstaller()
	if s.Status().TokenVerified || s.token != "" {
		t.Fatal("token survived session close")
	}
	s.OpenInstaller()
	if err := s.StartDownload("ko"); err == nil || err.Error() != "token_required" {
		t.Fatalf("new session reused a token: %v", err)
	}
	entries, _ := os.ReadDir(s.root)
	if len(entries) != 0 {
		t.Fatal("token check wrote persistent files")
	}
}

func TestClosingInstallerCancelsValidationAndDownload(t *testing.T) {
	for _, phase := range []string{"validation", "download"} {
		t.Run(phase, func(t *testing.T) {
			s := New(t.TempDir())
			s.supported = true
			s.OpenInstaller()
			entered, cancelled := make(chan struct{}), make(chan struct{})
			s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				close(entered)
				<-r.Context().Done()
				close(cancelled)
				return nil, r.Context().Err()
			})}
			done := make(chan error, 1)
			if phase == "validation" {
				go func() { done <- s.VerifyToken("test-secret") }()
			} else {
				s.token = "test-secret"
				if err := s.StartDownload("ko"); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("request never started")
			}
			s.CloseInstaller()
			select {
			case <-cancelled:
			case <-time.After(time.Second):
				t.Fatal("request not cancelled")
			}
			if phase == "validation" {
				select {
				case err := <-done:
					if err == nil {
						t.Fatal("cancelled validation succeeded")
					}
				case <-time.After(time.Second):
					t.Fatal("validation stuck")
				}
			}
			deadline := time.Now().Add(time.Second)
			for s.Status().Busy && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if s.Status().Busy || s.Status().TokenVerified {
				t.Fatal("session did not settle")
			}
		})
	}
}

func TestDownloadValidatesBeforePublishing(t *testing.T) {
	payload := []byte("model data")
	sha := sha256.Sum256(payload)
	git := sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(payload))), payload...))
	for _, hashType := range []string{"sha256", "git"} {
		for _, scenario := range []string{"complete", "truncated", "corrupt", "cancelled"} {
			t.Run(hashType+"/"+scenario, func(t *testing.T) {
				s := New(t.TempDir())
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "Bearer test-secret" {
						t.Error("missing token")
					}
					switch scenario {
					case "complete":
						w.Write(payload)
					case "truncated":
						w.Write(payload[:3])
					case "corrupt":
						w.Write(bytes.Repeat([]byte("x"), len(payload)))
					case "cancelled":
						cancel()
						<-r.Context().Done()
					}
				}))
				defer server.Close()
				file := modelFile{Size: int64(len(payload)), SHA256: hex.EncodeToString(sha[:])}
				if hashType == "git" {
					file.SHA256 = ""
					file.GitBlob = hex.EncodeToString(git[:])
				}
				dest := filepath.Join(s.root, "model")
				err := s.download(ctx, server.URL, "test-secret", dest, file, nil)
				if scenario == "complete" {
					if err != nil {
						t.Fatal(err)
					}
					b, _ := os.ReadFile(dest)
					if !bytes.Equal(b, payload) {
						t.Fatal("wrong file")
					}
				} else {
					if err == nil {
						t.Fatal("invalid download accepted")
					}
					if _, err := os.Stat(dest); !os.IsNotExist(err) {
						t.Fatal("partial file published")
					}
				}
				entries, _ := os.ReadDir(s.root)
				for _, e := range entries {
					if strings.HasSuffix(e.Name(), ".partial") {
						t.Fatal("temporary file leaked")
					}
				}
			})
		}
	}
}

func TestRuntimeExtractionOnlyPublishesRegularExecutable(t *testing.T) {
	for _, format := range []string{"tar.gz", "zip"} {
		for _, symlink := range []bool{false, true} {
			t.Run(fmt.Sprint(format, symlink), func(t *testing.T) {
				dir := t.TempDir()
				archive := filepath.Join(dir, "runtime."+format)
				dest := filepath.Join(dir, "ptts")
				f, _ := os.Create(archive)
				if format == "zip" {
					z := zip.NewWriter(f)
					h := &zip.FileHeader{Name: "../../ptts"}
					if symlink {
						h.SetMode(os.ModeSymlink | 0o777)
					} else {
						h.SetMode(0o700)
					}
					w, _ := z.CreateHeader(h)
					w.Write([]byte("executable"))
					z.Close()
				} else {
					gz := gzip.NewWriter(f)
					tw := tar.NewWriter(gz)
					h := &tar.Header{Name: "../../ptts", Size: 10, Mode: 0o700, Typeflag: tar.TypeReg}
					if symlink {
						h.Typeflag = tar.TypeSymlink
						h.Size = 0
						h.Linkname = "/tmp/other"
					}
					tw.WriteHeader(h)
					if !symlink {
						tw.Write([]byte("executable"))
					}
					tw.Close()
					gz.Close()
				}
				f.Close()
				err := extractRuntime(archive, dest)
				if symlink {
					if err == nil {
						t.Fatal("symlink accepted")
					}
					if _, err := os.Stat(dest); !os.IsNotExist(err) {
						t.Fatal("invalid executable published")
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					b, _ := os.ReadFile(dest)
					if string(b) != "executable" {
						t.Fatal("wrong executable")
					}
				}
			})
		}
	}
}

func TestCatalogAndPartialModelReadiness(t *testing.T) {
	if len(models) != 15 {
		t.Fatalf("languages: %d", len(models))
	}
	seen := map[string]bool{}
	for _, m := range models {
		if seen[m.Code] || len(m.Revision) != 40 || len(m.Files) != 4 {
			t.Fatalf("invalid manifest: %s", m.Code)
		}
		seen[m.Code] = true
		for _, f := range m.Files {
			if f.Size <= 0 || filepath.Base(f.Name) != f.Name || len(f.SHA256) != 64 && len(f.GitBlob) != 40 {
				t.Fatalf("invalid file %s/%s", m.Code, f.Name)
			}
		}
	}
	s := New(t.TempDir())
	model, _ := findModel("ko")
	dir := modelDirectory(s.root, model)
	os.MkdirAll(dir, 0o700)
	for _, file := range model.Files {
		f, err := os.Create(filepath.Join(dir, file.Name))
		if err != nil {
			t.Fatal(err)
		}
		f.Truncate(file.Size)
		f.Close()
	}
	if !s.modelInstalled(model) {
		t.Fatal("complete model missing")
	}
	os.Truncate(filepath.Join(dir, "model.q8.gguf"), 100)
	if s.modelInstalled(model) {
		t.Fatal("partial model accepted")
	}
}

func TestSpeedAndLongTextAudio(t *testing.T) {
	for _, v := range []struct {
		step int
		want float64
	}{{-9, .5}, {-5, .5}, {0, 0}, {3, -.3}, {5, -.5}, {9, -.5}} {
		if DurationDelta(v.step) != v.want {
			t.Fatalf("speed %d", v.step)
		}
	}
	text := strings.Repeat("日本語のテスト。", 500)
	chunks := textChunks(text)
	if strings.Join(chunks, "") != text {
		t.Fatal("text lost during chunking")
	}
	for _, chunk := range chunks {
		if len([]rune(chunk)) > 800 {
			t.Fatal("unbounded command argument")
		}
	}
	wav := testWAV([]byte{1, 2, 3, 4})
	merged, err := appendWAV(append([]byte(nil), wav...), wav)
	if err != nil || len(merged) != 52 || binary.LittleEndian.Uint32(merged[40:44]) != 8 {
		t.Fatalf("bad merged WAV: %v", err)
	}
	if _, err := appendWAV(nil, wav[:43]); err == nil {
		t.Fatal("invalid audio accepted")
	}
}

func testWAV(pcm []byte) []byte {
	b := make([]byte, 44)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+len(pcm)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 24000)
	binary.LittleEndian.PutUint32(b[28:], 48000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(pcm)))
	return append(b, pcm...)
}
