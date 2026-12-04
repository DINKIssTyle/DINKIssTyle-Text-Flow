//go:build windows

package ocr

import (
	"context"
	"errors"
)

func RecognizePNG(_ []byte, _ string) (Result, error) {
	return Result{}, errors.New("Apple Vision OCR is available only on macOS")
}

func RecognizePNGContext(_ context.Context, _ []byte, _ string) (Result, error) {
	return Result{}, errors.New("Apple Vision OCR is available only on macOS")
}

func WarmUp(_ string) error {
	return nil
}

func WarmUpContext(_ context.Context, _ string) error {
	return nil
}

func SupportedLanguages() ([]string, error) {
	return []string{}, nil
}

func RunWorkerIfRequested(_ []string) bool {
	return false
}

func Shutdown() {}
