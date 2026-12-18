//go:build gio && !ios && !yakker_portable

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -Wno-deprecated-declarations
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

// The caller is a worker goroutine. AppKit owns the panel on its main
// queue, where completion also runs. Never block Gio's event loop.
static void yakker_cancel_picker(int *flag) {
    __atomic_store_n(flag, 1, __ATOMIC_RELEASE);
}

static char *yakker_picker(const char *title, const char *directory, const char *name,
                           int save, int folder, int backup, int *cancelled) {
    if ([NSThread isMainThread]) return NULL;
    dispatch_semaphore_t finished = dispatch_semaphore_create(0);
    __block NSSavePanel *panel = nil;
    __block char *result = NULL;
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            if (save) {
                panel = [NSSavePanel savePanel];
                if (*name) panel.nameFieldStringValue = [NSString stringWithUTF8String:name];
            } else {
                NSOpenPanel *open = [NSOpenPanel openPanel];
                open.canChooseDirectories = folder;
                open.canChooseFiles = !folder;
                open.allowsMultipleSelection = NO;
                panel = open;
            }
            panel.title = [NSString stringWithUTF8String:title];
            panel.canCreateDirectories = folder || save;
            if (*directory) {
                panel.directoryURL = [NSURL fileURLWithPath:[NSString stringWithUTF8String:directory]
                                                isDirectory:YES];
            }
            if (!folder) panel.allowedFileTypes = @[backup ? @"json" : @"opus"];
            [panel beginWithCompletionHandler:^(NSModalResponse response) {
                if (response == NSModalResponseOK) {
                    NSURL *url = panel.URL;
                    if (url.isFileURL && url.fileSystemRepresentation)
                        result = strdup(url.fileSystemRepresentation);
                } else if (response == NSModalResponseCancel) {
                    result = strdup("");
                }
                panel = nil;
                dispatch_semaphore_signal(finished);
            }];
        }
    });
    while (dispatch_semaphore_wait(finished, dispatch_time(DISPATCH_TIME_NOW, 100*NSEC_PER_MSEC))) {
        if (__atomic_load_n(cancelled, __ATOMIC_ACQUIRE)) {
            // A late cancellation can only address this request's panel.
            dispatch_async(dispatch_get_main_queue(), ^{ [panel cancel:nil]; });
            dispatch_semaphore_wait(finished, DISPATCH_TIME_FOREVER);
            break;
        }
    }
    return result;
}

static void yakker_reveal(const char *path) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
        dispatch_async(dispatch_get_main_queue(), ^{
            [[NSWorkspace sharedWorkspace] activateFileViewerSelectingURLs:@[url]];
        });
    }
}
*/
import "C"

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"unsafe"
)

const nativeFiles = true
const recordingAlerts = false

func macText(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

func macPickerLocation(kind, path string) (dir, name string, err error) {
	if !macText(path) {
		return "", "", errors.New("invalid file name")
	}
	switch kind {
	case "open", "save":
		if filepath.IsAbs(path) {
			dir = filepath.Dir(path)
		}
		if kind == "save" && path != "" {
			name = filepath.Base(path)
		}
	case "folder":
		if filepath.IsAbs(path) {
			dir = path
		}
	default:
		return "", "", errors.New("unknown file picker")
	}
	// A first clip can precede the creation of the recording folder.
	for dir != "" {
		if info, e := os.Stat(dir); e == nil && info.IsDir() {
			break
		}
		next := filepath.Dir(dir)
		if next == dir {
			dir = ""
			break
		}
		dir = next
	}
	return dir, name, nil
}

func choose(ctx context.Context, kind, title, path string, backup bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !macText(title) {
		return "", errors.New("invalid picker title")
	}
	dir, name, err := macPickerLocation(kind, path)
	if err != nil {
		return "", err
	}
	caption, initial, filename := C.CString(title), C.CString(dir), C.CString(name)
	defer C.free(unsafe.Pointer(caption))
	defer C.free(unsafe.Pointer(initial))
	defer C.free(unsafe.Pointer(filename))
	var save, folder, metadata C.int
	if kind == "save" {
		save = 1
	}
	if kind == "folder" {
		folder = 1
	}
	if backup {
		metadata = 1
	}
	// Synchronize cancellation with completion before freeing the C flag.
	flag := (*C.int)(C.calloc(1, C.sizeof_int))
	if flag == nil {
		return "", errors.New("could not allocate file picker")
	}
	defer C.free(unsafe.Pointer(flag))
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { C.yakker_cancel_picker(flag); close(done) })
	result := C.yakker_picker(caption, initial, filename, save, folder, metadata, flag)
	if !stop() {
		<-done
	}
	defer C.free(unsafe.Pointer(result))
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if result == nil {
		return "", errors.New("file picker failed")
	}
	selected := C.GoString(result)
	if selected != "" && !filepath.IsAbs(selected) {
		return "", errors.New("choose a local file or folder")
	}
	return selected, nil
}

func showInFolder(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !macText(path) || !filepath.IsAbs(path) {
		return errors.New("expected a local file path")
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.yakker_reveal(p)
	return nil
}
