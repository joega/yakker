//go:build gio && !yakker_portable

package main

/*
#cgo LDFLAGS: -lole32 -lshell32 -luuid -luser32
#define COBJMACROS
#include <windows.h>
#include <shlobj.h>

// Each call initializes and releases a single-threaded COM apartment on
// the caller's thread. No shell interface escapes that apartment.
static HRESULT yakker_choose(uintptr_t owner, int save, int folder, int backup,
                              const WCHAR *title, const WCHAR *dir,
                              const WCHAR *name, WCHAR **path) {
    HRESULT hr = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
    if (FAILED(hr)) return hr;
    IFileDialog *dlg = NULL;
    IShellItem *item = NULL;
    hr = CoCreateInstance(save ? &CLSID_FileSaveDialog : &CLSID_FileOpenDialog,
                          NULL, CLSCTX_INPROC_SERVER, &IID_IFileDialog, (void **)&dlg);
    if (FAILED(hr)) goto done;
    FILEOPENDIALOGOPTIONS flags;
    hr = IFileDialog_GetOptions(dlg, &flags);
    if (FAILED(hr)) goto done;
    flags |= FOS_FORCEFILESYSTEM | FOS_NOCHANGEDIR | FOS_DONTADDTORECENT | FOS_PATHMUSTEXIST;
    if (folder) flags = (flags & ~FOS_FILEMUSTEXIST) | FOS_PICKFOLDERS;
    else if (!save) flags |= FOS_FILEMUSTEXIST;
    // The editor only receives a path. Its separate Save action always
    // rejects collisions, so never offer to overwrite or create a probe.
    if (save) flags = (flags & ~FOS_OVERWRITEPROMPT) | FOS_NOTESTFILECREATE;
    hr = IFileDialog_SetOptions(dlg, flags);
    if (FAILED(hr)) goto done;
    hr = IFileDialog_SetTitle(dlg, title);
    if (FAILED(hr)) goto done;
    if (!folder) {
        COMDLG_FILTERSPEC filters[] = {
            {backup ? L"Yakker backups" : L"Opus audio", backup ? L"*.json" : L"*.opus"},
            {L"All files", L"*.*"}
        };
        hr = IFileDialog_SetFileTypes(dlg, 2, filters);
        if (FAILED(hr)) goto done;
        hr = IFileDialog_SetDefaultExtension(dlg, backup ? L"json" : L"opus");
        if (FAILED(hr)) goto done;
        if (*name) IFileDialog_SetFileName(dlg, name);
    }
    // The first recording or clip can precede folder creation.
    if (*dir && SUCCEEDED(SHCreateItemFromParsingName(dir, NULL, &IID_IShellItem, (void **)&item))) {
        IFileDialog_SetFolder(dlg, item);
        if (folder) IFileDialog_SetFileName(dlg, dir);
        IShellItem_Release(item);
        item = NULL;
    }
    hr = IFileDialog_Show(dlg, (HWND)owner);
    if (SUCCEEDED(hr)) hr = IFileDialog_GetResult(dlg, &item);
    if (SUCCEEDED(hr)) hr = IShellItem_GetDisplayName(item, SIGDN_FILESYSPATH, path);
done:
    if (item) IShellItem_Release(item);
    if (dlg) IFileDialog_Release(dlg);
    CoUninitialize();
    return hr;
}

static BOOL CALLBACK yakker_cancel_window(HWND hwnd, LPARAM unused) {
    WCHAR cls[32];
    if (GetClassNameW(hwnd, cls, 32) && lstrcmpW(cls, L"#32770") == 0)
        PostMessageW(hwnd, WM_CLOSE, 0, 0);
    return TRUE;
}

static void yakker_cancel_dialog(DWORD tid) {
    EnumThreadWindows(tid, yakker_cancel_window, 0);
}

static HRESULT yakker_reveal(const WCHAR *path) {
    HRESULT hr = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
    if (FAILED(hr)) return hr;
    PIDLIST_ABSOLUTE item = NULL;
    hr = SHParseDisplayName(path, NULL, &item, 0, NULL);
    if (SUCCEEDED(hr)) {
        hr = SHOpenFolderAndSelectItems(item, 0, NULL, 0);
        CoTaskMemFree(item);
    }
    CoUninitialize();
    return hr;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const nativeFiles = true

func dialogString(s string) (*C.WCHAR, error) {
	p, err := windows.UTF16PtrFromString(s)
	return (*C.WCHAR)(unsafe.Pointer(p)), err
}

func localWindowsPath(path string) bool {
	return filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2 && (len(path) == 3 || filepath.IsLocal(path[3:]))
}

func choose(ctx context.Context, kind, title, path string, backup bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var save, folder, metadata C.int
	switch kind {
	case "open":
	case "save":
		save = 1
	case "folder":
		folder = 1
	default:
		return "", errors.New("unknown file picker")
	}
	if backup {
		metadata = 1
	}
	dir, name := "", ""
	if localWindowsPath(path) {
		dir = path
		if kind != "folder" {
			dir, name = filepath.Dir(path), filepath.Base(path)
		}
	}
	caption, err := dialogString(title)
	if err != nil {
		return "", err
	}
	initial, err := dialogString(dir)
	if err != nil {
		return "", err
	}
	filename, err := dialogString(name)
	if err != nil {
		return "", err
	}

	// A request can expire while the shell creates the dialog. Keep the
	// thread reserved until cancellation can no longer target its windows.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := C.DWORD(windows.GetCurrentThreadId())
	done, stopped := make(chan struct{}), make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		for {
			C.yakker_cancel_dialog(tid)
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
	var out *C.WCHAR
	hr := C.yakker_choose(C.uintptr_t(windowsPlayerHandle()), save, folder, metadata, caption, initial, filename, &out)
	close(done)
	if !stop() {
		<-stopped
	}
	if out != nil {
		defer C.CoTaskMemFree(C.LPVOID(unsafe.Pointer(out)))
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if uint32(hr) == 0x800704c7 { // HRESULT_FROM_WIN32(ERROR_CANCELLED)
		return "", nil
	}
	if hr < 0 || out == nil {
		return "", fmt.Errorf("Windows file picker failed (0x%08x)", uint32(hr))
	}
	selected := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(out)))
	if !localWindowsPath(selected) {
		return "", errors.New("choose a local file or folder")
	}
	return selected, nil
}

func showInFolder(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !localWindowsPath(path) {
		return errors.New("expected a local path")
	}
	p, err := dialogString(path)
	if err != nil {
		return err
	}
	if hr := C.yakker_reveal(p); hr < 0 {
		return fmt.Errorf("Explorer could not locate the file (0x%08x)", uint32(hr))
	}
	return nil
}
