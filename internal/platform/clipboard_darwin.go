//go:build darwin

package platform

/*
#cgo CFLAGS: -mmacosx-version-min=12.0 -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static bool DKSTWriteUTF8TextToClipboard(const unsigned char *bytes, int length) {
	if (length < 0) {
		return false;
	}
	__block bool ok = false;
	void (^writeBlock)(void) = ^{
		@autoreleasepool {
			NSString *text = [[[NSString alloc]
				initWithBytes:bytes
				length:(NSUInteger)length
				encoding:NSUTF8StringEncoding] autorelease];
			if (text == nil) {
				ok = false;
				return;
			}
			NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
			[pasteboard clearContents];
			ok = [pasteboard setString:text forType:NSPasteboardTypeString];
		}
	};
	if ([NSThread isMainThread]) {
		writeBlock();
	} else {
		dispatch_sync(dispatch_get_main_queue(), writeBlock);
	}
	return ok;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// WriteClipboardText publishes UTF-8 text directly through NSPasteboard.
// This avoids pbcopy's locale-dependent decoding when launched from a GUI app.
func WriteClipboardText(text string) error {
	data := []byte(text)
	var bytes *C.uchar
	if len(data) > 0 {
		bytes = (*C.uchar)(unsafe.Pointer(&data[0]))
	}
	if !bool(C.DKSTWriteUTF8TextToClipboard(bytes, C.int(len(data)))) {
		return errors.New("macOS pasteboard rejected the UTF-8 text")
	}
	return nil
}
