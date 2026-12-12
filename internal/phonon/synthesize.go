package phonon

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

func (s *Service) Synthesize(ctx context.Context, text, language string, speed int) ([]byte, error) {
	if !s.supported {
		return nil, errors.New("Phonon is not supported on this operating system or CPU; check TTS settings for the requirements")
	}
	model, err := findModel(language)
	if err != nil {
		return nil, err
	}
	if !regularFile(s.runtimePath(), 0) || !s.modelInstalled(model) {
		return nil, errors.New("the Phonon runtime or selected language is not installed; open TTS settings to install it")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "dkst-phonon-*")
	if err != nil {
		return nil, errors.New("storage_error")
	}
	defer os.RemoveAll(dir)
	var result []byte
	for _, chunk := range textChunks(text) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		output := dir + string(os.PathSeparator) + "speech.wav"
		cmd := exec.CommandContext(ctx, s.runtimePath(), "--model", modelDirectory(s.root, model), "--lang", language,
			"--quant", "q8", "--device", "cpu", "--condition", fmt.Sprintf("duration_delta=%.1f", DurationDelta(speed)),
			"-o", output, "--", chunk)
		cmd.Env = offlineEnvironment()
		configureCommand(cmd)
		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Do not forward CLI logs (which may contain the spoken text).
			return nil, errors.New("runtime_execution_failed: Phonon could not run. On macOS, check Privacy & Security for permission to open ptts.")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := os.Stat(output)
		if err != nil || info.Size() > 256<<20 {
			return nil, errors.New("invalid_audio")
		}
		data, err := os.ReadFile(output)
		if err != nil {
			return nil, errors.New("invalid_audio")
		}
		result, err = appendWAV(result, data)
		if err != nil {
			return nil, err
		}
		_ = os.Remove(output)
	}
	if len(result) == 0 {
		return nil, errors.New("empty_audio")
	}
	return result, nil
}

func offlineEnvironment() []string {
	var result []string
	for _, env := range os.Environ() {
		key := strings.ToUpper(strings.SplitN(env, "=", 2)[0])
		if key == "HF_TOKEN" || key == "HUGGING_FACE_HUB_TOKEN" || key == "HF_HUB_OFFLINE" || key == "RUST_LOG" {
			continue
		}
		result = append(result, env)
	}
	return append(result, "HF_HUB_OFFLINE=1", "RUST_LOG=off")
}

// Bound command arguments on Windows and avoid very long single generations.
func textChunks(text string) []string {
	runes := []rune(strings.TrimSpace(text))
	var chunks []string
	for len(runes) > 0 {
		n := len(runes)
		if n > 800 {
			n = 800
			for i := n - 1; i >= n/2; i-- {
				if unicode.IsSpace(runes[i]) || strings.ContainsRune(".!?。！？", runes[i]) {
					n = i + 1
					break
				}
			}
		}
		chunk := strings.TrimSpace(string(runes[:n]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		runes = runes[n:]
	}
	return chunks
}

// The pinned CLI writes a canonical mono 16-bit PCM WAV (44-byte header).
func appendWAV(result, data []byte) ([]byte, error) {
	if len(data) < 44 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WAVEfmt " ||
		binary.LittleEndian.Uint32(data[16:20]) != 16 || binary.LittleEndian.Uint16(data[20:22]) != 1 ||
		binary.LittleEndian.Uint16(data[22:24]) != 1 || binary.LittleEndian.Uint16(data[34:36]) != 16 ||
		string(data[36:40]) != "data" || int(binary.LittleEndian.Uint32(data[40:44])) != len(data)-44 || (len(data)-44)%2 != 0 {
		return nil, errors.New("invalid_audio")
	}
	if len(result) == 0 {
		return data, nil
	}
	if !bytes.Equal(result[12:36], data[12:36]) || len(result)+len(data)-44 > 256<<20 {
		return nil, errors.New("invalid_audio")
	}
	result = append(result, data[44:]...)
	binary.LittleEndian.PutUint32(result[4:8], uint32(len(result)-8))
	binary.LittleEndian.PutUint32(result[40:44], uint32(len(result)-44))
	return result, nil
}
