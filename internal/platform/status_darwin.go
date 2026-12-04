//go:build darwin

package platform

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework ApplicationServices -framework AppKit -framework UniformTypeIdentifiers -framework Carbon
#import <ApplicationServices/ApplicationServices.h>
#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Carbon/Carbon.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static void DKSTSetAXTimeout(AXUIElementRef element) {
    if (element != NULL) {
        AXUIElementSetMessagingTimeout(element, 0.5f);
    }
}

static void DKSTRunOnMainThread(void (^block)(void)) {
    if ([NSThread isMainThread]) {
        @autoreleasepool {
            block();
        }
        return;
    }
    dispatch_sync(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            block();
        }
    });
}

static int DKSTAccessibilityTrusted(void) {
    return AXIsProcessTrusted();
}

static int DKSTRequestAccessibilityPermission(void) {
    @autoreleasepool {
        NSDictionary *options = @{(__bridge id)kAXTrustedCheckOptionPrompt: @YES};
        return AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
    }
}

static int DKSTScreenRecordingGranted(void) {
    if (@available(macOS 10.15, *)) {
        return CGPreflightScreenCaptureAccess();
    }
    return 1;
}

static int DKSTRequestScreenRecordingPermission(void) {
    if (@available(macOS 10.15, *)) {
        return CGRequestScreenCaptureAccess();
    }
    return 1;
}

static char* DKSTFrontmostAppName(void) {
    @autoreleasepool {
        NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
        NSString *value = [app localizedName] ?: @"";
        return strdup([value UTF8String]);
    }
}

static char* DKSTFrontmostBundleID(void) {
    @autoreleasepool {
        NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
        NSString *value = [app bundleIdentifier] ?: @"";
        return strdup([value UTF8String]);
    }
}

static char* DKSTAppNameForPID(pid_t pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        NSString *value = [app localizedName] ?: @"";
        return strdup([value UTF8String]);
    }
}

static char* DKSTBundleIDForPID(pid_t pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        NSString *value = [app bundleIdentifier] ?: @"";
        return strdup([value UTF8String]);
    }
}

static int DKSTFrontmostPID(void) {
    @autoreleasepool {
        NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
        return (int)[app processIdentifier];
    }
}

static int DKSTWaitForFrontmostPID(pid_t pid, int timeoutMilliseconds) {
    int attempts = timeoutMilliseconds / 20;
    for (int i = 0; i < attempts; i++) {
        if (DKSTFrontmostPID() == pid) {
            return 1;
        }
        usleep(20000);
    }
    return DKSTFrontmostPID() == pid ? 1 : 0;
}

static int DKSTActivatePID(pid_t pid) {
    @autoreleasepool {
        if (pid <= 0 || pid == getpid()) {
            return 0;
        }
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if (app == nil) {
            return 0;
        }
        return [app activateWithOptions:NSApplicationActivateIgnoringOtherApps] ? 1 : 0;
    }
}

static char* DKSTAppNameForBundlePath(const char *path) {
    @autoreleasepool {
        if (path == NULL) {
            return strdup("");
        }
        NSString *bundlePath = [NSString stringWithUTF8String:path] ?: @"";
        NSBundle *bundle = [NSBundle bundleWithPath:bundlePath];
        NSString *value = [[bundle localizedInfoDictionary] objectForKey:@"CFBundleDisplayName"];
        if (value == nil || [value length] == 0) {
            value = [[bundle infoDictionary] objectForKey:@"CFBundleDisplayName"];
        }
        if (value == nil || [value length] == 0) {
            value = [[bundle localizedInfoDictionary] objectForKey:@"CFBundleName"];
        }
        if (value == nil || [value length] == 0) {
            value = [[bundle infoDictionary] objectForKey:@"CFBundleName"];
        }
        if (value == nil || [value length] == 0) {
            value = [[bundlePath lastPathComponent] stringByDeletingPathExtension];
        }
        return strdup([value UTF8String]);
    }
}

static char* DKSTBundleIDForBundlePath(const char *path) {
    @autoreleasepool {
        if (path == NULL) {
            return strdup("");
        }
        NSString *bundlePath = [NSString stringWithUTF8String:path] ?: @"";
        NSBundle *bundle = [NSBundle bundleWithPath:bundlePath];
        NSString *value = [bundle bundleIdentifier] ?: @"";
        return strdup([value UTF8String]);
    }
}

static char* DKSTCopySelectedTextFromElement(AXUIElementRef element) {
    @autoreleasepool {
        if (element == NULL) {
            return strdup("");
        }
        DKSTSetAXTimeout(element);

        CFTypeRef selectedValue = NULL;
        AXError selectedError = AXUIElementCopyAttributeValue(
            element,
            kAXSelectedTextAttribute,
            &selectedValue
        );
        if (selectedError == kAXErrorSuccess && selectedValue != NULL && CFGetTypeID(selectedValue) == CFStringGetTypeID()) {
            NSString *selected = (__bridge NSString *)selectedValue;
            char *result = strdup([selected UTF8String]);
            CFRelease(selectedValue);
            return result;
        }
        if (selectedValue != NULL) {
            CFRelease(selectedValue);
        }

        CFTypeRef rangeValue = NULL;
        AXError rangeError = AXUIElementCopyAttributeValue(
            element,
            kAXSelectedTextRangeAttribute,
            &rangeValue
        );
        if (rangeError != kAXErrorSuccess || rangeValue == NULL) {
            return strdup("");
        }

        CFTypeRef rangedText = NULL;
        AXError textError = AXUIElementCopyParameterizedAttributeValue(
            element,
            kAXStringForRangeParameterizedAttribute,
            rangeValue,
            &rangedText
        );
        CFRelease(rangeValue);
        if (textError != kAXErrorSuccess || rangedText == NULL) {
            return strdup("");
        }

        char *result = NULL;
        if (CFGetTypeID(rangedText) == CFStringGetTypeID()) {
            NSString *selected = (__bridge NSString *)rangedText;
            result = strdup([selected UTF8String]);
        } else {
            result = strdup("");
        }
        CFRelease(rangedText);
        return result;
    }
}

static char* DKSTSelectedTextByAccessibility(void) {
    @autoreleasepool {
        AXUIElementRef systemWide = AXUIElementCreateSystemWide();
        if (systemWide != NULL) {
            DKSTSetAXTimeout(systemWide);
            AXUIElementRef focused = NULL;
            AXError focusedError = AXUIElementCopyAttributeValue(
                systemWide,
                kAXFocusedUIElementAttribute,
                (CFTypeRef *)&focused
            );
            CFRelease(systemWide);
            if (focusedError == kAXErrorSuccess && focused != NULL) {
                char *selected = DKSTCopySelectedTextFromElement(focused);
                CFRelease(focused);
                if (strlen(selected) > 0) {
                    return selected;
                }
                free(selected);
            }
        }

        NSRunningApplication *frontmost = [[NSWorkspace sharedWorkspace] frontmostApplication];
        pid_t pid = [frontmost processIdentifier];
        if (pid <= 0) {
            return strdup("");
        }

        AXUIElementRef app = AXUIElementCreateApplication(pid);
        if (app == NULL) {
            return strdup("");
        }
        DKSTSetAXTimeout(app);
        AXUIElementRef focused = NULL;
        AXError focusedError = AXUIElementCopyAttributeValue(
            app,
            kAXFocusedUIElementAttribute,
            (CFTypeRef *)&focused
        );
        CFRelease(app);
        if (focusedError != kAXErrorSuccess || focused == NULL) {
            return strdup("");
        }

        char *result = DKSTCopySelectedTextFromElement(focused);
        CFRelease(focused);
        return result;
    }
}

static char* DKSTSelectedTextByAccessibilityForPID(pid_t pid) {
    @autoreleasepool {
        if (pid <= 0 || pid == getpid()) {
            return strdup("");
        }

        AXUIElementRef app = AXUIElementCreateApplication(pid);
        if (app == NULL) {
            return strdup("");
        }
        DKSTSetAXTimeout(app);

        AXUIElementRef focused = NULL;
        AXError focusedError = AXUIElementCopyAttributeValue(
            app,
            kAXFocusedUIElementAttribute,
            (CFTypeRef *)&focused
        );
        CFRelease(app);
        if (focusedError != kAXErrorSuccess || focused == NULL) {
            return strdup("");
        }

        char *result = DKSTCopySelectedTextFromElement(focused);
        CFRelease(focused);
        return result;
    }
}

static int DKSTIsElementEditable(AXUIElementRef element) {
    if (element == NULL) {
        return 0;
    }
    DKSTSetAXTimeout(element);

    int isTextInputRole = 0;
    CFTypeRef roleValue = NULL;
    AXError roleError = AXUIElementCopyAttributeValue(
        element,
        kAXRoleAttribute,
        &roleValue
    );
    if (roleError == kAXErrorSuccess && roleValue != NULL) {
        if (CFGetTypeID(roleValue) == CFStringGetTypeID()) {
            NSString *role = (__bridge NSString *)roleValue;
            if ([role isEqualToString:(__bridge NSString *)kAXStaticTextRole]) {
                CFRelease(roleValue);
                return 0;
            }
            isTextInputRole =
                [role isEqualToString:(__bridge NSString *)kAXTextFieldRole] ||
                [role isEqualToString:(__bridge NSString *)kAXTextAreaRole];
        }
        CFRelease(roleValue);
    }

    Boolean isSettable = false;
    AXError settableError = AXUIElementIsAttributeSettable(element, kAXValueAttribute, &isSettable);
    if (settableError == kAXErrorSuccess && isSettable) {
        return 1;
    }

    settableError = AXUIElementIsAttributeSettable(element, kAXSelectedTextAttribute, &isSettable);
    if (settableError == kAXErrorSuccess && isSettable) {
        return 1;
    }

    settableError = AXUIElementIsAttributeSettable(element, kAXSelectedTextRangeAttribute, &isSettable);
    if (settableError == kAXErrorSuccess && isSettable) {
        return 1;
    }

    CFTypeRef editableValue = NULL;
    AXError editableError = AXUIElementCopyAttributeValue(
        element,
        CFSTR("AXEditable"),
        &editableValue
    );
    if (editableError == kAXErrorSuccess && editableValue != NULL) {
        int editable = CFGetTypeID(editableValue) == CFBooleanGetTypeID() &&
            CFBooleanGetValue((CFBooleanRef)editableValue);
        CFRelease(editableValue);
        return editable;
    }

    // Some rich-text and canvas editors accept keyboard input and paste but do
    // not expose their text value as settable through Accessibility.
    if (isTextInputRole) {
        return 1;
    }

    return 0;
}

static int DKSTIsElementOrAncestorEditable(AXUIElementRef element) {
    if (element == NULL) {
        return 0;
    }

    const int maxDepth = 8;
    AXUIElementRef current = (AXUIElementRef)CFRetain(element);
    for (int depth = 0; depth < maxDepth; depth++) {
        if (DKSTIsElementEditable(current)) {
            CFRelease(current);
            return 1;
        }

        CFTypeRef parentValue = NULL;
        AXError parentError = AXUIElementCopyAttributeValue(
            current,
            kAXParentAttribute,
            &parentValue
        );
        if (parentError != kAXErrorSuccess ||
            parentValue == NULL ||
            CFGetTypeID(parentValue) != AXUIElementGetTypeID()) {
            if (parentValue != NULL) {
                CFRelease(parentValue);
            }
            break;
        }

        AXUIElementRef parent = (AXUIElementRef)parentValue;
        if (CFEqual(current, parent)) {
            CFRelease(parent);
            break;
        }

        CFRelease(current);
        current = parent;
    }

    CFRelease(current);
    return 0;
}

static int DKSTIsFocusedElementEditableForPID(pid_t pid) {
    @autoreleasepool {
        if (pid <= 0 || pid == getpid()) {
            AXUIElementRef systemWide = AXUIElementCreateSystemWide();
            if (systemWide != NULL) {
                DKSTSetAXTimeout(systemWide);
                AXUIElementRef focused = NULL;
                AXError focusedError = AXUIElementCopyAttributeValue(
                    systemWide,
                    kAXFocusedUIElementAttribute,
                    (CFTypeRef *)&focused
                );
                CFRelease(systemWide);
                if (focusedError == kAXErrorSuccess && focused != NULL) {
                    int editable = DKSTIsElementOrAncestorEditable(focused);
                    CFRelease(focused);
                    return editable;
                }
            }
            return 0;
        }

        AXUIElementRef app = AXUIElementCreateApplication(pid);
        if (app == NULL) {
            return 0;
        }
        DKSTSetAXTimeout(app);

        AXUIElementRef focused = NULL;
        AXError focusedError = AXUIElementCopyAttributeValue(
            app,
            kAXFocusedUIElementAttribute,
            (CFTypeRef *)&focused
        );
        CFRelease(app);
        if (focusedError != kAXErrorSuccess || focused == NULL) {
            return 0;
        }

        int editable = DKSTIsElementOrAncestorEditable(focused);
        CFRelease(focused);
        return editable;
    }
}


static NSArray<NSDictionary<NSPasteboardType, NSData *> *> *DKSTSnapshotPasteboard(NSPasteboard *pasteboard) {
    NSMutableArray<NSDictionary<NSPasteboardType, NSData *> *> *snapshot = [NSMutableArray array];
    for (NSPasteboardItem *item in [pasteboard pasteboardItems]) {
        NSMutableDictionary<NSPasteboardType, NSData *> *types = [NSMutableDictionary dictionary];
        for (NSPasteboardType type in [item types]) {
            NSData *data = [item dataForType:type];
            if (data != nil) {
                [types setObject:data forKey:type];
            }
        }
        if ([types count] > 0) {
            [snapshot addObject:types];
        }
    }
    return [snapshot copy];
}

static void DKSTRestorePasteboard(NSPasteboard *pasteboard, NSArray<NSDictionary<NSPasteboardType, NSData *> *> *snapshot) {
    [pasteboard clearContents];
    if (snapshot == nil || [snapshot count] == 0) {
        return;
    }

    NSMutableArray<NSPasteboardItem *> *items = [NSMutableArray arrayWithCapacity:[snapshot count]];
    for (NSDictionary<NSPasteboardType, NSData *> *types in snapshot) {
        NSPasteboardItem *item = [[NSPasteboardItem alloc] init];
        for (NSPasteboardType type in types) {
            [item setData:[types objectForKey:type] forType:type];
        }
        [items addObject:item];
        [item release];
    }
    [pasteboard writeObjects:items];
}

static NSArray<NSDictionary<NSPasteboardType, NSData *> *> *DKSTPendingPasteboardSnapshot = nil;
static NSUInteger DKSTPasteGeneration = 0;

static void DKSTPostModifierKeyUpsToPID(pid_t pid) {
    CGKeyCode modifiers[] = {56, 60, 59, 62, 58, 61, 55, 54};
    size_t count = sizeof(modifiers) / sizeof(modifiers[0]);
    for (size_t i = 0; i < count; i++) {
        CGEventRef up = CGEventCreateKeyboardEvent(NULL, modifiers[i], false);
        if (up == NULL) {
            continue;
        }
        CGEventSetFlags(up, 0);
        if (pid > 0 && pid != getpid()) {
            CGEventPostToPid(pid, up);
        } else {
            CGEventPost(kCGSessionEventTap, up);
        }
        CFRelease(up);
    }
}

static void DKSTPostModifierKeyUpsToHID(void) {
    CGKeyCode modifiers[] = {56, 60, 59, 62, 58, 61, 55, 54};
    size_t count = sizeof(modifiers) / sizeof(modifiers[0]);
    for (size_t i = 0; i < count; i++) {
        CGEventRef up = CGEventCreateKeyboardEvent(NULL, modifiers[i], false);
        if (up == NULL) {
            continue;
        }
        CGEventSetFlags(up, 0);
        CGEventPost(kCGHIDEventTap, up);
        CFRelease(up);
    }
}

static void DKSTPostCommandShortcutToPID(pid_t pid, CGKeyCode keyCode) {
    CGEventRef commandDown = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)55, true);
    CGEventRef keyDown = CGEventCreateKeyboardEvent(NULL, keyCode, true);
    CGEventRef keyUp = CGEventCreateKeyboardEvent(NULL, keyCode, false);
    CGEventRef commandUp = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)55, false);
    if (commandDown == NULL || keyDown == NULL || keyUp == NULL || commandUp == NULL) {
        if (commandDown != NULL) {
            CFRelease(commandDown);
        }
        if (keyDown != NULL) {
            CFRelease(keyDown);
        }
        if (keyUp != NULL) {
            CFRelease(keyUp);
        }
        if (commandUp != NULL) {
            CFRelease(commandUp);
        }
        return;
    }

    CGEventSetFlags(commandDown, kCGEventFlagMaskCommand);
    CGEventSetFlags(keyDown, kCGEventFlagMaskCommand);
    CGEventSetFlags(keyUp, kCGEventFlagMaskCommand);
    CGEventSetFlags(commandUp, 0);
    if (pid > 0 && pid != getpid()) {
        CGEventPostToPid(pid, commandDown);
        usleep(10000);
        CGEventPostToPid(pid, keyDown);
        usleep(20000);
        CGEventPostToPid(pid, keyUp);
        usleep(10000);
        CGEventPostToPid(pid, commandUp);
    } else {
        CGEventPost(kCGSessionEventTap, commandDown);
        usleep(10000);
        CGEventPost(kCGSessionEventTap, keyDown);
        usleep(20000);
        CGEventPost(kCGSessionEventTap, keyUp);
        usleep(10000);
        CGEventPost(kCGSessionEventTap, commandUp);
    }
    CFRelease(commandDown);
    CFRelease(keyDown);
    CFRelease(keyUp);
    CFRelease(commandUp);
    DKSTPostModifierKeyUpsToPID(pid);
}

static void DKSTPostCommandShortcutToHID(CGKeyCode keyCode) {
    CGEventRef commandDown = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)55, true);
    CGEventRef keyDown = CGEventCreateKeyboardEvent(NULL, keyCode, true);
    CGEventRef keyUp = CGEventCreateKeyboardEvent(NULL, keyCode, false);
    CGEventRef commandUp = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)55, false);
    if (commandDown == NULL || keyDown == NULL || keyUp == NULL || commandUp == NULL) {
        if (commandDown != NULL) {
            CFRelease(commandDown);
        }
        if (keyDown != NULL) {
            CFRelease(keyDown);
        }
        if (keyUp != NULL) {
            CFRelease(keyUp);
        }
        if (commandUp != NULL) {
            CFRelease(commandUp);
        }
        return;
    }

    CGEventSetFlags(commandDown, kCGEventFlagMaskCommand);
    CGEventSetFlags(keyDown, kCGEventFlagMaskCommand);
    CGEventSetFlags(keyUp, kCGEventFlagMaskCommand);
    CGEventSetFlags(commandUp, 0);
    CGEventPost(kCGHIDEventTap, commandDown);
    usleep(10000);
    CGEventPost(kCGHIDEventTap, keyDown);
    usleep(20000);
    CGEventPost(kCGHIDEventTap, keyUp);
    usleep(10000);
    CGEventPost(kCGHIDEventTap, commandUp);
    CFRelease(commandDown);
    CFRelease(keyDown);
    CFRelease(keyUp);
    CFRelease(commandUp);
    DKSTPostModifierKeyUpsToHID();
}

static void DKSTPostCopyShortcutToPID(pid_t pid) {
    DKSTPostCommandShortcutToPID(pid, (CGKeyCode)8);
}

static void DKSTWaitForModifierKeysUp(void) {
    CGEventFlags modifierMask =
        kCGEventFlagMaskShift |
        kCGEventFlagMaskControl |
        kCGEventFlagMaskAlternate |
        kCGEventFlagMaskCommand;

    for (int i = 0; i < 30; i++) {
        CGEventFlags flags = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
        if ((flags & modifierMask) == 0) {
            return;
        }
        usleep(20000);
    }
}

static void DKSTPostCopyShortcutToHID(void) {
    DKSTPostCommandShortcutToHID((CGKeyCode)8);
}

static char *DKSTReadCopiedStringFromMainQueue(NSInteger oldChangeCount) {
    for (int i = 0; i < 18; i++) {
        usleep(30000);
        __block char *copied = NULL;
        __block BOOL changed = NO;
        DKSTRunOnMainThread(^{
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            if ([pasteboard changeCount] != oldChangeCount) {
                changed = YES;
                NSString *value = [pasteboard stringForType:NSPasteboardTypeString] ?: @"";
                copied = strdup([value UTF8String]);
            }
        });
        if (changed) {
            return copied != NULL ? copied : strdup("");
        }
    }
    return strdup("");
}

static void DKSTPostPasteShortcutToPID(pid_t pid) {
    DKSTPostCommandShortcutToPID(pid, (CGKeyCode)9);
}

static int DKSTElementHasAttribute(AXUIElementRef element, CFStringRef attribute) {
    if (element == NULL || attribute == NULL) {
        return 0;
    }
    CFTypeRef value = NULL;
    AXError err = AXUIElementCopyAttributeValue(element, attribute, &value);
    if (err == kAXErrorSuccess && value != NULL) {
        CFRelease(value);
        return 1;
    }
    if (value != NULL) {
        CFRelease(value);
    }
    return 0;
}

static int DKSTIsWebOrDOMElement(AXUIElementRef element) {
    if (element == NULL) {
        return 0;
    }
    if (DKSTElementHasAttribute(element, CFSTR("AXDOMClassList")) ||
        DKSTElementHasAttribute(element, CFSTR("AXDOMIdentifier"))) {
        return 1;
    }

    AXUIElementRef current = (AXUIElementRef)CFRetain(element);
    int isWeb = 0;
    for (int depth = 0; depth < 16 && current != NULL; depth++) {
        DKSTSetAXTimeout(current);
        CFTypeRef roleValue = NULL;
        AXError roleError = AXUIElementCopyAttributeValue(current, kAXRoleAttribute, &roleValue);
        if (roleError == kAXErrorSuccess && roleValue != NULL) {
            if (CFGetTypeID(roleValue) == CFStringGetTypeID()) {
                NSString *role = (__bridge NSString *)roleValue;
                if ([role isEqualToString:@"AXWebArea"]) {
                    isWeb = 1;
                }
            }
            CFRelease(roleValue);
        }
        if (isWeb) {
            break;
        }

        CFTypeRef parentValue = NULL;
        AXError parentError = AXUIElementCopyAttributeValue(current, kAXParentAttribute, &parentValue);
        CFRelease(current);
        current = NULL;
        if (parentError != kAXErrorSuccess || parentValue == NULL || CFGetTypeID(parentValue) != AXUIElementGetTypeID()) {
            if (parentValue != NULL) {
                CFRelease(parentValue);
            }
            break;
        }
        current = (AXUIElementRef)parentValue;
    }
    if (current != NULL) {
        CFRelease(current);
    }
    return isWeb;
}

static int DKSTIsFocusedElementWebOrDOMForPID(pid_t pid) {
    @autoreleasepool {
        if (pid <= 0 || pid == getpid()) {
            return 0;
        }
        AXUIElementRef app = AXUIElementCreateApplication(pid);
        if (app == NULL) {
            return 0;
        }
        DKSTSetAXTimeout(app);

        AXUIElementRef focused = NULL;
        AXError focusedError = AXUIElementCopyAttributeValue(
            app,
            kAXFocusedUIElementAttribute,
            (CFTypeRef *)&focused
        );
        CFRelease(app);
        if (focusedError != kAXErrorSuccess || focused == NULL) {
            return 0;
        }
        DKSTSetAXTimeout(focused);
        int isWeb = DKSTIsWebOrDOMElement(focused);
        CFRelease(focused);
        return isWeb;
    }
}

static int DKSTReplaceTextByAccessibilityForPID(pid_t pid, const char *replacement) {
    @autoreleasepool {
        if (pid <= 0 || pid == getpid() || replacement == NULL) {
            return 0;
        }

        AXUIElementRef app = AXUIElementCreateApplication(pid);
        if (app == NULL) {
            return 0;
        }
        DKSTSetAXTimeout(app);

        AXUIElementRef focused = NULL;
        AXError focusedError = AXUIElementCopyAttributeValue(
            app,
            kAXFocusedUIElementAttribute,
            (CFTypeRef *)&focused
        );
        CFRelease(app);
        if (focusedError != kAXErrorSuccess || focused == NULL) {
            return 0;
        }
        DKSTSetAXTimeout(focused);

        // Web/Electron rich-text editors (contenteditable, ProseMirror, TipTap, etc.)
        // handle Cmd+V paste safely without corrupting surrounding nodes or formatting.
        if (DKSTIsWebOrDOMElement(focused)) {
            CFRelease(focused);
            return 0;
        }

        // Only replace via kAXSelectedTextAttribute (never rewrite kAXValueAttribute,
        // which overwrites the entire document/post and strips rich-text formatting).
        Boolean isSettable = false;
        AXError settableError = AXUIElementIsAttributeSettable(
            focused,
            kAXSelectedTextAttribute,
            &isSettable
        );
        if (settableError != kAXErrorSuccess || !isSettable) {
            CFRelease(focused);
            return 0;
        }

        CFTypeRef selectedRef = NULL;
        AXError selectedError = AXUIElementCopyAttributeValue(
            focused,
            kAXSelectedTextAttribute,
            &selectedRef
        );
        if (selectedError != kAXErrorSuccess || selectedRef == NULL || CFGetTypeID(selectedRef) != CFStringGetTypeID()) {
            if (selectedRef != NULL) {
                CFRelease(selectedRef);
            }
            CFRelease(focused);
            return 0;
        }
        NSUInteger selectedLength = [(__bridge NSString *)selectedRef length];
        CFRelease(selectedRef);
        if (selectedLength == 0) {
            CFRelease(focused);
            return 0;
        }

        NSString *insert = [NSString stringWithUTF8String:replacement] ?: @"";
        AXError setError = AXUIElementSetAttributeValue(
            focused,
            kAXSelectedTextAttribute,
            (__bridge CFTypeRef)insert
        );

        CFRelease(focused);
        return setError == kAXErrorSuccess ? 1 : 0;
    }
}

static int DKSTReplaceSelectedTextForPID(pid_t pid, const char *replacement, int preferPaste) {
    if (pid <= 0 || pid == getpid() || replacement == NULL) {
        return 0;
    }

    DKSTWaitForModifierKeysUp();
    DKSTPostModifierKeyUpsToPID(pid);
    if (preferPaste != 1 && DKSTReplaceTextByAccessibilityForPID(pid, replacement) == 1) {
        DKSTPostModifierKeyUpsToPID(pid);
        return 1;
    }

    __block NSUInteger pasteGeneration = 0;
    __block NSInteger replacementChangeCount = 0;
    DKSTRunOnMainThread(^{
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        if (DKSTPendingPasteboardSnapshot == nil) {
            DKSTPendingPasteboardSnapshot = DKSTSnapshotPasteboard(pasteboard);
        }
        pasteGeneration = ++DKSTPasteGeneration;

        NSString *text = [NSString stringWithUTF8String:replacement] ?: @"";
        [pasteboard clearContents];
        [pasteboard setString:text forType:NSPasteboardTypeString];
        replacementChangeCount = [pasteboard changeCount];
        DKSTActivatePID(pid);
    });

    // Perform focus wait, modifier settle, and synthetic paste off the main thread
    // so AppKit/Wails UI and the keyboard event tap stay responsive.
    DKSTWaitForFrontmostPID(pid, preferPaste == 1 ? 900 : 650);
    DKSTWaitForModifierKeysUp();
    DKSTPostModifierKeyUpsToPID(pid);
    usleep(80000);
    DKSTPostPasteShortcutToPID(pid);
    DKSTPostModifierKeyUpsToPID(pid);

    int64_t restoreDelay = preferPaste == 1 ? 1000000000LL : 750000000LL;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, restoreDelay), dispatch_get_main_queue(), ^{
        @autoreleasepool {
            if (pasteGeneration != DKSTPasteGeneration) {
                return;
            }
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            if ([pasteboard changeCount] == replacementChangeCount) {
                DKSTRestorePasteboard(pasteboard, DKSTPendingPasteboardSnapshot);
            }
            [DKSTPendingPasteboardSnapshot release];
            DKSTPendingPasteboardSnapshot = nil;
        }
    });
    return 1;
}

static char* DKSTSelectedTextByCopyShortcutForPID(pid_t pid) {
    __block NSArray<NSDictionary<NSPasteboardType, NSData *> *> *oldItems = nil;
    __block NSInteger oldChangeCount = 0;

    DKSTWaitForModifierKeysUp();
    DKSTRunOnMainThread(^{
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        oldItems = DKSTSnapshotPasteboard(pasteboard);
        [pasteboard clearContents];
        oldChangeCount = [pasteboard changeCount];
    });

    DKSTPostCopyShortcutToPID(pid);
    char *result = DKSTReadCopiedStringFromMainQueue(oldChangeCount);

    if (result[0] == '\0') {
        free(result);
        DKSTRunOnMainThread(^{
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            [pasteboard clearContents];
            oldChangeCount = [pasteboard changeCount];
        });
        DKSTPostCopyShortcutToHID();
        result = DKSTReadCopiedStringFromMainQueue(oldChangeCount);
    }

    DKSTRunOnMainThread(^{
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        DKSTRestorePasteboard(pasteboard, oldItems);
        [oldItems release];
        oldItems = nil;
    });
    return result;
}

*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

func CurrentStatus() Status {
	name := cString(C.DKSTFrontmostAppName())
	bundleID := cString(C.DKSTFrontmostBundleID())
	trusted := C.DKSTAccessibilityTrusted() == 1

	message := "Accessibility permission is required before global expansion can run."
	if trusted {
		message = "Accessibility permission is ready. Flow Engine event tap is the next step."
	}

	return Status{
		AccessibilityTrusted:   trusted,
		ScreenRecordingGranted: C.DKSTScreenRecordingGranted() == 1,
		SecureInputActive:      C.IsSecureEventInputEnabled() != 0,
		ActiveAppName:          name,
		ActiveBundleID:         bundleID,
		FlowEngineRunning:      false,
		Message:                message,
	}
}

func requestAccessibilityPermission() bool {
	return C.DKSTRequestAccessibilityPermission() == 1
}

func requestScreenRecordingPermission() bool {
	return C.DKSTRequestScreenRecordingPermission() == 1
}

func selectedText() (string, error) {
	if selected := cString(C.DKSTSelectedTextByAccessibility()); strings.TrimSpace(selected) != "" {
		return selected, nil
	}
	return cString(C.DKSTSelectedTextByCopyShortcutForPID(0)), nil
}

func selectedTextFromProcess(processID int) (string, error) {
	if processID <= 0 {
		return selectedText()
	}
	pid := C.pid_t(processID)
	// Web/Electron editors often flatten paragraph breaks in kAXSelectedTextAttribute;
	// prefer Cmd+C first so original line and paragraph breaks are preserved accurately.
	if C.DKSTIsFocusedElementWebOrDOMForPID(pid) == 1 {
		if selected := cString(C.DKSTSelectedTextByCopyShortcutForPID(pid)); strings.TrimSpace(selected) != "" {
			return selected, nil
		}
		return cString(C.DKSTSelectedTextByAccessibilityForPID(pid)), nil
	}
	if selected := cString(C.DKSTSelectedTextByAccessibilityForPID(pid)); strings.TrimSpace(selected) != "" {
		return selected, nil
	}
	return cString(C.DKSTSelectedTextByCopyShortcutForPID(pid)), nil
}

func replaceSelectedTextInProcess(processID int, replacement string, preferPaste bool) error {
	if processID <= 0 {
		return nil
	}
	value := C.CString(replacement)
	defer C.free(unsafe.Pointer(value))
	preferPasteValue := C.int(0)
	if preferPaste {
		preferPasteValue = 1
	}
	if C.DKSTReplaceSelectedTextForPID(C.pid_t(processID), value, preferPasteValue) != 1 {
		return errors.New("could not replace selected text in target application")
	}
	_ = activateProcess(processID)
	return nil
}

func insertTextAtCursorInProcess(processID int, text string) error {
	if processID <= 0 {
		return errors.New("insertion target process is missing")
	}
	value := C.CString(text)
	defer C.free(unsafe.Pointer(value))
	if C.DKSTReplaceSelectedTextForPID(C.pid_t(processID), value, 1) != 1 {
		return errors.New("could not insert text at the cursor")
	}
	return nil
}

func activateProcess(processID int) error {
	if processID <= 0 {
		return nil
	}
	C.DKSTActivatePID(C.pid_t(processID))
	return nil
}

func appInfoFromProcess(processID int) AppInfo {
	if processID <= 0 {
		return AppInfo{}
	}
	pid := C.pid_t(processID)
	return AppInfo{
		Name:     cString(C.DKSTAppNameForPID(pid)),
		BundleID: cString(C.DKSTBundleIDForPID(pid)),
	}
}

func appInfoFromBundlePath(path string) AppInfo {
	path = strings.TrimSpace(path)
	if path == "" {
		return AppInfo{}
	}
	value := C.CString(path)
	defer C.free(unsafe.Pointer(value))
	return AppInfo{
		Name:     cString(C.DKSTAppNameForBundlePath(value)),
		BundleID: cString(C.DKSTBundleIDForBundlePath(value)),
		Path:     path,
	}
}

func getFrontmostPID() int {
	return int(C.DKSTFrontmostPID())
}

func isFocusedElementEditableForProcess(processID int) bool {
	pid := C.pid_t(processID)
	return C.DKSTIsFocusedElementEditableForPID(pid) == 1
}

func cString(value *C.char) string {

	if value == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(value))
	return C.GoString(value)
}
