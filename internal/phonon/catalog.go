// Package phonon installs and runs the official local Phonon command.
package phonon

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
)

const Version = "0.8.5"

//go:embed catalog.json
var catalogJSON []byte

type modelFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	GitBlob string `json:"gitBlob"`
}

type Model struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	KoreanName string      `json:"koreanName"`
	Revision   string      `json:"revision"`
	Files      []modelFile `json:"files"`
}

var models = func() []Model {
	var result []Model
	if err := json.Unmarshal(catalogJSON, &result); err != nil {
		panic(err)
	}
	return result
}()

func findModel(code string) (Model, error) {
	for _, model := range models {
		if model.Code == code {
			return model, nil
		}
	}
	return Model{}, fmt.Errorf("unsupported Phonon language: %s", code)
}

func SupportsLanguage(code string) bool { _, err := findModel(code); return err == nil }

func modelDirectory(root string, model Model) string {
	return filepath.Join(root, "models", model.Code, model.Revision)
}

func modelURL(model Model, file string) string {
	return "https://huggingface.co/gradium/phonon-40m-" + model.Code + "/resolve/" + model.Revision + "/" + file
}

type runtimeAsset struct {
	Name, SHA256 string
	Size         int64
}

func assetFor(goos, arch string) (runtimeAsset, bool) {
	switch goos + "/" + arch {
	case "darwin/arm64":
		return runtimeAsset{"ptts-0.8.5-aarch64-apple-darwin.tar.gz", "8ea8afcbe3cb4495cf27f70605241796423a789714773a8144746e44f8f76856", 8621730}, true
	case "darwin/amd64":
		return runtimeAsset{"ptts-0.8.5-x86_64-apple-darwin.tar.gz", "1baa522f0448644a459932716db93264f5d8f136a21f171a26ad936994291069", 8877290}, true
	case "windows/amd64":
		return runtimeAsset{"ptts-0.8.5-x86_64-pc-windows-msvc.zip", "fd8b6c37be8dee6fca65b1e21becf6eeba75b323cfae3ccfce67196f51a18fd3", 7905328}, true
	default:
		return runtimeAsset{}, false
	}
}

// DurationDelta is a relative delivery condition, not a playback multiplier.
func DurationDelta(step int) float64 {
	if step < -5 {
		step = -5
	}
	if step > 5 {
		step = 5
	}
	return -float64(step) / 10
}
