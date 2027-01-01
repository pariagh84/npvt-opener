package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdlib.h>
#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <objc/runtime.h>

extern void goOpenFile(char *path);

static void openFiles(id self, SEL _cmd, NSApplication *app, NSArray<NSString *> *files) {
	if (files.count > 0) {
		goOpenFile((char *)files.firstObject.fileSystemRepresentation);
	}
	[app replyToOpenOrPrint:NSApplicationDelegateReplySuccess];
}

// The window toolkit owns the application delegate and has no hook for Finder's
// "open this file" event, so the standard delegate method is added to its class.
static int installOpenHandler(void) {
	Class cls = objc_getClass("GLFWApplicationDelegate");
	return cls && class_addMethod(cls, @selector(application:openFiles:), (IMP)openFiles, "v@:@@");
}

static char *chooseFile(void) {
	@autoreleasepool {
		NSOpenPanel *panel = [NSOpenPanel openPanel];
		panel.message = @"Choose an .npvt file";
		UTType *type = [UTType typeWithFilenameExtension:@"npvt"];
		if (type) {
			panel.allowedContentTypes = @[ type ];
			panel.allowsOtherFileTypes = YES;
		}
		if ([panel runModal] != NSModalResponseOK || !panel.URL) {
			return NULL;
		}
		return strdup(panel.URL.fileSystemRepresentation);
	}
}
*/
import "C"

import (
	"log"
	"unsafe"
)

// opened receives files that Finder asks the app to open. It is buffered
// because the first one can arrive before the window exists.
var opened = make(chan string, 8)

func init() {
	// Must happen before the toolkit starts the application.
	if C.installOpenHandler() == 0 {
		log.Print("could not register for Finder open events")
	}
}

//export goOpenFile
func goOpenFile(path *C.char) {
	select {
	case opened <- C.GoString(path):
	default:
	}
}

// chooseFile shows the standard macOS file picker; "" means cancelled.
func chooseFile() (string, bool) {
	p := C.chooseFile()
	if p == nil {
		return "", true
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), true
}
