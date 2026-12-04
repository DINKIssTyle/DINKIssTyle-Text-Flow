//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework CoreGraphics -framework CoreFoundation -framework Foundation -framework ImageIO -framework ScreenCaptureKit
#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>

typedef struct PinShotCaptureData {
	unsigned char* bytes;
	size_t length;
	char* error;
} PinShotCaptureData;

static char* pinShotCopyError(NSError* error, const char* fallback) {
	if (error != nil && error.localizedDescription != nil) {
		return strdup(error.localizedDescription.UTF8String);
	}
	return strdup(fallback);
}

@interface DKSTPinShotCaptureState : NSObject {
@public
	dispatch_semaphore_t semaphore;
	CGImageRef capturedImage;
	char* errorMessage;
	BOOL finished;
	BOOL timedOut;
}
@property(nonatomic, retain) id filter;
@property(nonatomic, retain) id configuration;
- (void)completeWithImage:(CGImageRef)image error:(NSError*)error fallback:(const char*)fallback;
- (void)completeWithErrorMessage:(const char*)message;
@end

@implementation DKSTPinShotCaptureState
- (instancetype)init {
	self = [super init];
	if (self != nil) {
		semaphore = dispatch_semaphore_create(0);
	}
	return self;
}

- (void)completeWithImage:(CGImageRef)image error:(NSError*)error fallback:(const char*)fallback {
	@synchronized(self) {
		if (finished) {
			return;
		}
		finished = YES;
		if (!timedOut) {
			if (image != NULL) {
				capturedImage = CGImageRetain(image);
			} else {
				errorMessage = pinShotCopyError(error, fallback);
			}
		}
	}
	dispatch_semaphore_signal(semaphore);
}

- (void)completeWithErrorMessage:(const char*)message {
	@synchronized(self) {
		if (finished) {
			return;
		}
		finished = YES;
		if (!timedOut) {
			errorMessage = strdup(message);
		}
	}
	dispatch_semaphore_signal(semaphore);
}

- (void)dealloc {
	if (capturedImage != NULL) {
		CGImageRelease(capturedImage);
		capturedImage = NULL;
	}
	if (errorMessage != NULL) {
		free(errorMessage);
		errorMessage = NULL;
	}
	[_configuration release];
	[_filter release];
	if (semaphore != NULL) {
		dispatch_release(semaphore);
		semaphore = NULL;
	}
	[super dealloc];
}
@end

static CGImageRef pinShotWaitForCaptureState(DKSTPinShotCaptureState* state, char** errorMessage) {
	const int64_t timeoutNanos = 10LL * NSEC_PER_SEC;
	long waited = dispatch_semaphore_wait(state->semaphore, dispatch_time(DISPATCH_TIME_NOW, timeoutNanos));
	CGImageRef resultImage = NULL;
	char* resultError = NULL;
	@synchronized(state) {
		if (waited != 0) {
			state->timedOut = YES;
			resultError = strdup("screen capture timed out");
		} else if (state->capturedImage != NULL) {
			resultImage = CGImageRetain(state->capturedImage);
		} else if (state->errorMessage != NULL) {
			resultError = strdup(state->errorMessage);
		} else {
			resultError = strdup("screen capture failed");
		}
	}
	if (resultImage == NULL && errorMessage != NULL) {
		*errorMessage = resultError != NULL ? resultError : strdup("screen capture failed");
	} else if (resultError != NULL) {
		free(resultError);
	}
	return resultImage;
}

static CGImageRef pinShotCaptureDisplayRegion(
	CGDirectDisplayID displayID,
	CGRect sourceRect,
	size_t pixelWidth,
	size_t pixelHeight,
	char** errorMessage
) {
#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 260000
	if (@available(macOS 26.0, *)) {
		DKSTPinShotCaptureState* state = [[DKSTPinShotCaptureState alloc] init];

		[SCShareableContent
			getShareableContentExcludingDesktopWindows:NO
			onScreenWindowsOnly:YES
			completionHandler:^(SCShareableContent* content, NSError* error) {
				@autoreleasepool {
					if (error != nil || content == nil) {
						[state completeWithImage:NULL error:error fallback:"unable to enumerate displays"];
						return;
					}
					SCDisplay* targetDisplay = nil;
					for (SCDisplay* display in content.displays) {
						if (display.displayID == displayID) {
							targetDisplay = display;
							break;
						}
					}
					if (targetDisplay == nil) {
						[state completeWithErrorMessage:"selected display is unavailable"];
						return;
					}

					SCContentFilter* filter = [[[SCContentFilter alloc] initWithDisplay:targetDisplay excludingWindows:@[]] autorelease];
					SCScreenshotConfiguration* configuration = [[[SCScreenshotConfiguration alloc] init] autorelease];
					configuration.width = pixelWidth;
					configuration.height = pixelHeight;
					configuration.showsCursor = NO;
					configuration.ignoreShadows = NO;
					configuration.ignoreClipping = NO;
					configuration.includeChildWindows = YES;
					configuration.displayIntent = SCScreenshotDisplayIntentLocal;
					configuration.dynamicRange = SCScreenshotDynamicRangeSDR;

					CGRect localSourceRect = sourceRect;
					if (fabs(sourceRect.size.width - targetDisplay.width) < 1.0 &&
						fabs(sourceRect.size.height - targetDisplay.height) < 1.0) {
						localSourceRect = CGRectMake(0, 0, targetDisplay.width, targetDisplay.height);
					} else {
						localSourceRect.origin.x -= targetDisplay.frame.origin.x;
						localSourceRect.origin.y -= targetDisplay.frame.origin.y;
					}
					configuration.sourceRect = localSourceRect;
					state.filter = filter;
					state.configuration = configuration;

					[SCScreenshotManager
						captureScreenshotWithFilter:filter
						configuration:configuration
						completionHandler:^(SCScreenshotOutput* output, NSError* captureError) {
							@autoreleasepool {
								[state completeWithImage:output.sdrImage error:captureError fallback:"screen capture returned no image"];
							}
						}
					];
				}
			}
		];

		CGImageRef capturedImage = pinShotWaitForCaptureState(state, errorMessage);
		[state release];
		return capturedImage;
	}
#endif

#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 150200
	if (@available(macOS 15.2, *)) {
		DKSTPinShotCaptureState* state = [[DKSTPinShotCaptureState alloc] init];

		[SCScreenshotManager
			captureImageInRect:sourceRect
			completionHandler:^(CGImageRef image, NSError* captureError) {
				@autoreleasepool {
					[state completeWithImage:image error:captureError fallback:"screen capture returned no image"];
				}
			}
		];

		CGImageRef capturedImage = pinShotWaitForCaptureState(state, errorMessage);
		[state release];
		return capturedImage;
	}
#endif

#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 140000
	if (@available(macOS 14.0, *)) {
		DKSTPinShotCaptureState* state = [[DKSTPinShotCaptureState alloc] init];

		[SCShareableContent
			getShareableContentExcludingDesktopWindows:NO
			onScreenWindowsOnly:NO
			completionHandler:^(SCShareableContent* content, NSError* error) {
				@autoreleasepool {
					if (error != nil || content == nil) {
						[state completeWithImage:NULL error:error fallback:"unable to enumerate displays"];
						return;
					}

					SCDisplay* targetDisplay = nil;
					for (SCDisplay* display in content.displays) {
						if (display.displayID == displayID) {
							targetDisplay = display;
							break;
						}
					}
					if (targetDisplay == nil) {
						[state completeWithErrorMessage:"selected display is unavailable"];
						return;
					}

					SCContentFilter* filter = [[[SCContentFilter alloc] initWithDisplay:targetDisplay excludingWindows:@[]] autorelease];
					SCStreamConfiguration* configuration = [[[SCStreamConfiguration alloc] init] autorelease];
					CGRect localSourceRect = sourceRect;
					localSourceRect.origin.x -= targetDisplay.frame.origin.x;
					localSourceRect.origin.y -= targetDisplay.frame.origin.y;
					configuration.sourceRect = localSourceRect;
					configuration.width = pixelWidth;
					configuration.height = pixelHeight;
					configuration.scalesToFit = YES;
					configuration.showsCursor = NO;
					state.filter = filter;
					state.configuration = configuration;

					[SCScreenshotManager
						captureImageWithFilter:filter
						configuration:configuration
						completionHandler:^(CGImageRef image, NSError* captureError) {
							@autoreleasepool {
								[state completeWithImage:image error:captureError fallback:"screen capture returned no image"];
							}
						}
					];
				}
			}
		];

		CGImageRef capturedImage = pinShotWaitForCaptureState(state, errorMessage);
		[state release];
		return capturedImage;
	}
#endif

	CGRect displayBounds = CGDisplayBounds(displayID);
	CGRect localSourceRect = sourceRect;
	localSourceRect.origin.x -= displayBounds.origin.x;
	localSourceRect.origin.y -= displayBounds.origin.y;
	CGImageRef image = CGDisplayCreateImageForRect(displayID, localSourceRect);
	if (image == NULL) {
		*errorMessage = strdup("screen capture returned no image");
	}
	return image;
}

static PinShotCaptureData pinShotCapturePNG(
	uint32_t displayID,
	double x,
	double y,
	double width,
	double height,
	size_t pixelWidth,
	size_t pixelHeight
) {
	PinShotCaptureData result = {0};
	@autoreleasepool {
		char* captureError = NULL;
		CGImageRef image = pinShotCaptureDisplayRegion(
			(CGDirectDisplayID)displayID,
			CGRectMake(x, y, width, height),
			pixelWidth,
			pixelHeight,
			&captureError
		);
		if (image == NULL) {
			result.error = captureError != NULL ? captureError : strdup("screen capture failed");
			return result;
		}

		CFMutableDataRef data = CFDataCreateMutable(kCFAllocatorDefault, 0);
		CGImageDestinationRef destination = CGImageDestinationCreateWithData(
			data,
			CFSTR("public.png"),
			1,
			NULL
		);
		if (destination == NULL) {
			CGImageRelease(image);
			CFRelease(data);
			result.error = strdup("failed to prepare PNG encoder");
			return result;
		}

		CGImageDestinationAddImage(destination, image, NULL);
		Boolean encoded = CGImageDestinationFinalize(destination);
		CGImageRelease(image);
		CFRelease(destination);
		if (!encoded) {
			CFRelease(data);
			result.error = strdup("failed to encode screen capture");
			return result;
		}

		CFIndex length = CFDataGetLength(data);
		if (length <= 0) {
			CFRelease(data);
			result.error = strdup("screen capture returned an empty image");
			return result;
		}
		result.bytes = malloc((size_t)length);
		if (result.bytes == NULL) {
			CFRelease(data);
			result.error = strdup("failed to allocate screen capture buffer");
			return result;
		}
		memcpy(result.bytes, CFDataGetBytePtr(data), (size_t)length);
		result.length = (size_t)length;
		CFRelease(data);
	}
	return result;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"unsafe"
)

func CaptureScreenRegion(ctx context.Context, rect ScreenCaptureRect) (ScreenCaptureResult, error) {
	return captureScreenRegion(ctx, rect, false)
}

// CaptureScreenSnapshot captures a temporary full-display image without the
// base64 copy and final-attachment size limit used by CaptureScreenRegion.
func CaptureScreenSnapshot(ctx context.Context, rect ScreenCaptureRect) (ScreenCaptureResult, error) {
	return captureScreenRegion(ctx, rect, true)
}

func captureScreenRegion(
	ctx context.Context,
	rect ScreenCaptureRect,
	temporarySnapshot bool,
) (ScreenCaptureResult, error) {
	if rect.DisplayID != "" && rect.Width > 1 && rect.Height > 1 {
		if err := ctx.Err(); err != nil {
			return ScreenCaptureResult{Canceled: true}, nil
		}
		displayID, err := strconv.ParseUint(rect.DisplayID, 10, 32)
		if err != nil {
			return ScreenCaptureResult{}, fmt.Errorf("invalid display ID: %w", err)
		}
		if rect.PixelWidth <= 1 || rect.PixelHeight <= 1 {
			return ScreenCaptureResult{}, errors.New("screen capture pixel size is empty")
		}
		captured := C.pinShotCapturePNG(
			C.uint32_t(displayID),
			C.double(rect.X),
			C.double(rect.Y),
			C.double(rect.Width),
			C.double(rect.Height),
			C.size_t(rect.PixelWidth),
			C.size_t(rect.PixelHeight),
		)
		if captured.error != nil {
			defer C.free(unsafe.Pointer(captured.error))
			return ScreenCaptureResult{}, fmt.Errorf(
				"screen capture failed: %s",
				C.GoString(captured.error),
			)
		}
		if captured.bytes == nil || captured.length == 0 {
			return ScreenCaptureResult{}, errors.New("screen capture returned an empty image")
		}
		defer C.free(unsafe.Pointer(captured.bytes))
		data := C.GoBytes(unsafe.Pointer(captured.bytes), C.int(captured.length))
		var result ScreenCaptureResult
		if temporarySnapshot {
			result, err = screenCaptureSnapshotFromPNG(data)
		} else {
			result, err = screenCaptureResultFromPNG(data)
		}
		if err != nil {
			return ScreenCaptureResult{}, err
		}
		if result.Width != rect.PixelWidth || result.Height != rect.PixelHeight {
			return ScreenCaptureResult{}, fmt.Errorf(
				"screen capture resolution mismatch: expected %dx%d, got %dx%d",
				rect.PixelWidth,
				rect.PixelHeight,
				result.Width,
				result.Height,
			)
		}
		return result, nil
	}

	tempDir, err := os.MkdirTemp("", "dkst-text-flow-screen-capture-")
	if err != nil {
		return ScreenCaptureResult{}, fmt.Errorf("failed to prepare screen capture: %w", err)
	}
	defer os.RemoveAll(tempDir)

	outputPath := filepath.Join(tempDir, "capture.png")
	arguments := []string{"-x", "-t", "png", "-i"}
	arguments = append(arguments, outputPath)
	command := exec.CommandContext(ctx, "/usr/sbin/screencapture", arguments...)
	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return ScreenCaptureResult{Canceled: true}, nil
		}
		if _, statErr := os.Stat(outputPath); errors.Is(statErr, os.ErrNotExist) {
			return ScreenCaptureResult{Canceled: true}, nil
		}
		return ScreenCaptureResult{}, fmt.Errorf("screen capture failed: %w", err)
	}

	data, err := os.ReadFile(outputPath)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return ScreenCaptureResult{Canceled: true}, nil
	}
	if err != nil {
		return ScreenCaptureResult{}, fmt.Errorf("failed to read screen capture: %w", err)
	}
	return screenCaptureResultFromPNG(data)
}
