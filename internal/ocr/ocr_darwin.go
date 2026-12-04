//go:build darwin

package ocr

/*
#cgo darwin CFLAGS: -x objective-c -fblocks
#cgo darwin LDFLAGS: -framework Foundation -framework AppKit -framework Vision -framework ImageIO -framework CoreGraphics -framework CoreText

#include <stdlib.h>

char *DKSTVisionRecognizeText(
	const unsigned char *data,
	size_t length,
	const char *language,
	int usesCPUOnly,
	char **errorMessage
);
int DKSTVisionWarmUp(const char *language, int usesCPUOnly, char **errorMessage);
char *DKSTVisionSupportedLanguages(char **errorMessage);
void DKSTInstallOCRPowerObserver(void);
void DKSTRemoveOCRPowerObserver(void);
*/
import "C"

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const (
	defaultRecognizeTimeout = 45 * time.Second
	defaultWarmUpTimeout    = 60 * time.Second
	defaultLanguagesTimeout = 15 * time.Second
	defaultWorkerIdleTTL    = 15 * time.Minute
)

var (
	directRecognitionMu sync.Mutex
	powerObserverOnce   sync.Once
)

//export DKSTOCRWakeNotification
func DKSTOCRWakeNotification() {
	go defaultWorkerManager.Reset("system wake")
}

func installPowerObserverOnce() {
	powerObserverOnce.Do(func() {
		C.DKSTInstallOCRPowerObserver()
	})
}

func RecognizePNG(data []byte, language string) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultRecognizeTimeout)
	defer cancel()
	return RecognizePNGContext(ctx, data, language)
}

func RecognizePNGContext(ctx context.Context, data []byte, language string) (Result, error) {
	if len(data) == 0 {
		return Result{}, errors.New("OCR image data is empty")
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), defaultRecognizeTimeout)
		defer cancel()
	}
	installPowerObserverOnce()
	return defaultWorkerManager.Recognize(ctx, data, normalizeLanguage(language))
}

// WarmUp performs a real recognition request on a small in-memory text image.
// It shares the worker serialization lock with user requests so Vision is never
// asked to load or run more than one OCR model at a time.
func WarmUp(language string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultWarmUpTimeout)
	defer cancel()
	return WarmUpContext(ctx, language)
}

func WarmUpContext(ctx context.Context, language string) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), defaultWarmUpTimeout)
		defer cancel()
	}
	installPowerObserverOnce()
	return defaultWorkerManager.WarmUp(ctx, normalizeLanguage(language))
}

func SupportedLanguages() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultLanguagesTimeout)
	defer cancel()
	return defaultWorkerManager.SupportedLanguages(ctx)
}

// Shutdown terminates any running OCR worker process and detaches power observers.
func Shutdown() {
	defaultWorkerManager.Shutdown()
	C.DKSTRemoveOCRPowerObserver()
}

func recognizePNGDirect(data []byte, language string, usesCPUOnly bool) (Result, error) {
	if len(data) == 0 {
		return Result{}, errors.New("OCR image data is empty")
	}

	language = normalizeLanguage(language)
	cLanguage := C.CString(language)
	defer C.free(unsafe.Pointer(cLanguage))

	cpuFlag := C.int(0)
	if usesCPUOnly {
		cpuFlag = 1
	}

	directRecognitionMu.Lock()
	defer directRecognitionMu.Unlock()

	var cError *C.char
	cText := C.DKSTVisionRecognizeText(
		(*C.uchar)(unsafe.Pointer(&data[0])),
		C.size_t(len(data)),
		cLanguage,
		cpuFlag,
		&cError,
	)
	if cError != nil {
		defer C.free(unsafe.Pointer(cError))
		return Result{}, errors.New(C.GoString(cError))
	}
	if cText == nil {
		return Result{}, errors.New("Apple Vision OCR returned no result")
	}
	defer C.free(unsafe.Pointer(cText))
	return Result{Text: strings.TrimSpace(C.GoString(cText))}, nil
}

func warmUpDirect(language string, usesCPUOnly bool) error {
	cLanguage := C.CString(normalizeLanguage(language))
	defer C.free(unsafe.Pointer(cLanguage))

	cpuFlag := C.int(0)
	if usesCPUOnly {
		cpuFlag = 1
	}

	directRecognitionMu.Lock()
	defer directRecognitionMu.Unlock()

	var cError *C.char
	if C.DKSTVisionWarmUp(cLanguage, cpuFlag, &cError) == 0 {
		if cError != nil {
			defer C.free(unsafe.Pointer(cError))
			return errors.New(C.GoString(cError))
		}
		return errors.New("Apple Vision OCR warm-up failed")
	}
	if cError != nil {
		defer C.free(unsafe.Pointer(cError))
		return errors.New(C.GoString(cError))
	}
	return nil
}

func supportedLanguagesDirect() ([]string, error) {
	directRecognitionMu.Lock()
	defer directRecognitionMu.Unlock()

	var cError *C.char
	cLanguages := C.DKSTVisionSupportedLanguages(&cError)
	if cError != nil {
		defer C.free(unsafe.Pointer(cError))
		return nil, errors.New(C.GoString(cError))
	}
	if cLanguages == nil {
		return []string{}, nil
	}
	defer C.free(unsafe.Pointer(cLanguages))

	var languages []string
	for _, language := range strings.Split(C.GoString(cLanguages), "\n") {
		language = strings.TrimSpace(language)
		if language != "" {
			languages = append(languages, language)
		}
	}
	return languages, nil
}

func normalizeLanguage(language string) string {
	language = strings.TrimSpace(language)
	if language == "" {
		return LanguageAutomatic
	}
	return language
}
