//go:build darwin && cgo

package actions

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <errno.h>
#include <stdlib.h>
#include <string.h>

// Devuelve 0 si path llegó a la papelera, y deja en trashed dónde quedó. Si no, devuelve
// el errno que reporta macOS, o -1 si no dio uno, y deja el mensaje en message. Quien
// llama libera los textos.
static int buscador_trash(const char *path, char **trashed, char **message) {
	@autoreleasepool {
		NSString *name = [[NSFileManager defaultManager] stringWithFileSystemRepresentation:path length:strlen(path)];
		if (name == nil) {
			return EINVAL;
		}
		NSURL *url = [NSURL fileURLWithPath:name];
		NSURL *result = nil;
		NSError *error = nil;
		if ([[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&result error:&error]) {
			if (result != nil) {
				*trashed = strdup([result fileSystemRepresentation]);
			}
			return 0;
		}
		int code = -1;
		if (error != nil) {
			*message = strdup([[error localizedDescription] UTF8String]);
			NSError *cause = error;
			while (cause != nil && ![[cause domain] isEqualToString:NSPOSIXErrorDomain]) {
				cause = [[cause userInfo] objectForKey:NSUnderlyingErrorKey];
			}
			if (cause != nil) {
				code = (int)[cause code];
			} else if ([[error domain] isEqualToString:NSCocoaErrorDomain] && [error code] == NSFileWriteNoPermissionError) {
				code = EACCES;
			}
		}
		return code;
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

func trashItem(path string) (string, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var trashed, message *C.char
	defer func() {
		C.free(unsafe.Pointer(trashed))
		C.free(unsafe.Pointer(message))
	}()

	code := C.buscador_trash(name, &trashed, &message)
	if code == 0 {
		return C.GoString(trashed), nil
	}
	detail := C.GoString(message)
	if code > 0 {
		return "", fmt.Errorf("%s: %w", detail, unix.Errno(code))
	}
	return "", errors.New(detail)
}
