#import <Cocoa/Cocoa.h>
#include <assert.h>
#include <stdio.h>
#include <unistd.h>

// Integration test: receive real WindowServer events in this process only.
// Never post to the foreground app, activate a window or touch the clipboard.
static void PostTestKey(CGEventTapLocation location, CGEventRef event) {
    assert(CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode) == 36);
    CGEventPostToPid(getpid(), event);
}

static NSPasteboard *testPasteboard;

// Substitute only the foreground-app lookup and general clipboard. The
// production paste function still writes a real, isolated named pasteboard.
@interface TestWorkspace : NSObject
+ (id)sharedWorkspace;
- (NSRunningApplication *)frontmostApplication;
@end
@implementation TestWorkspace
+ (id)sharedWorkspace {
    static TestWorkspace *workspace;
    if (workspace == nil) workspace = [[TestWorkspace alloc] init];
    return workspace;
}
- (NSRunningApplication *)frontmostApplication {
    assert([NSThread isMainThread]);
    return [NSRunningApplication currentApplication];
}
@end

@interface TestPasteboard : NSObject
+ (id)generalPasteboard;
- (NSInteger)clearContents;
- (BOOL)setString:(NSString *)text forType:(NSPasteboardType)type;
- (NSString *)stringForType:(NSPasteboardType)type;
@end
@implementation TestPasteboard
+ (id)generalPasteboard {
    static TestPasteboard *pasteboard;
    if (pasteboard == nil) pasteboard = [[TestPasteboard alloc] init];
    return pasteboard;
}
- (NSInteger)clearContents {
    assert([NSThread isMainThread]);
    return [testPasteboard clearContents];
}
- (BOOL)setString:(NSString *)text forType:(NSPasteboardType)type {
    assert([NSThread isMainThread]);
    return [testPasteboard setString:text forType:type];
}
- (NSString *)stringForType:(NSPasteboardType)type {
    return [testPasteboard stringForType:type];
}
@end

#define CGEventPost PostTestKey
#define NSWorkspace TestWorkspace
#define NSPasteboard TestPasteboard
#include "../flowengine_darwin.m"
#undef NSWorkspace
#undef NSPasteboard

void DKSTKeyboardInput(char *value, int backspace) {}

static NSString *const snippetText = @"wails3 task darwin:package:universal";

@interface PasteTestView : NSTextView
@property(nonatomic) int pasteCount;
@end

@implementation PasteTestView
- (void)paste:(id)sender {
    self.pasteCount++;
    [self insertText:[testPasteboard stringForType:NSPasteboardTypeString] replacementRange:self.selectedRange];
}
@end

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        [NSApp finishLaunching];
        testPasteboard = [NSPasteboard pasteboardWithName:[NSString stringWithFormat:@"DKSTTextFlow.paste-test.%d", getpid()]];
        PasteTestView *view = [[PasteTestView alloc] initWithFrame:NSMakeRect(0, 0, 800, 400)];
        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"Edit"];
        NSMenuItem *paste = [[NSMenuItem alloc] initWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
        paste.target = view;
        paste.keyEquivalentModifierMask = NSEventModifierFlagCommand;
        [menu addItem:paste];

        dispatch_async(dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
            usleep(100000);
            for (int i = 0; i < 3; i++) {
                DKSTPasteText([snippetText UTF8String]);
                usleep(150000);
                DKSTPostKey(36);
                usleep(30000);
            }
        });

        int bareV = 0, returns = 0;
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:5];
        while ([deadline timeIntervalSinceNow] > 0 && returns < 3) {
            NSEvent *event = [NSApp nextEventMatchingMask:NSEventMaskAny untilDate:deadline inMode:NSDefaultRunLoopMode dequeue:YES];
            if (event == nil) break;
            if (event.type != NSEventTypeKeyDown) continue;
            if (event.keyCode == 9 && (event.modifierFlags & NSEventModifierFlagCommand) == 0) bareV++;
            if (![menu performKeyEquivalent:event]) {
                [view keyDown:event];
            }
            if (event.keyCode == 36) returns++;
        }
        NSString *expected = [NSString stringWithFormat:@"%@\n%@\n%@\n", snippetText, snippetText, snippetText];
        printf("paste delivery: pastes=%d returns=%d bareV=%d exactText=%d\n", view.pasteCount, returns, bareV, [view.string isEqualToString:expected]);
        assert(view.pasteCount == 3);
        assert(returns == 3);
        assert(bareV == 0);
        assert([view.string isEqualToString:expected]);
        [testPasteboard releaseGlobally];
        [paste release];
        [menu release];
        [view release];
    }
    return 0;
}
