//go:build gio && !yakker_portable

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsDialogBoundaries(t *testing.T) {
	for p, want := range map[string]bool{
		`C:\Users\José\選択.opus`: true, `D:\`: true, `C:relative`: false, `\relative`: false,
		`\\host\folder\file`: false, `\\?\C:\file`: false, `\\.\pipe\name`: false, `C:\clip.opus:stream`: false, `C:\NUL`: false,
	} {
		if localWindowsPath(p) != want {
			t.Errorf("invalid path classification %q", p)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := choose(ctx, "open", "", "", false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := choose(t.Context(), "other", "", "", false); err == nil {
		t.Fatal("unknown dialog kind")
	}
	if _, err := choose(t.Context(), "save", "bad\x00title", "", false); err == nil {
		t.Fatal("embedded NUL accepted")
	}
	if err := showInFolder(ctx, `C:\file`); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := showInFolder(t.Context(), "relative"); err == nil {
		t.Fatal("accepted relative path")
	}
}

// Run on a dedicated Windows desktop or an isolated Wine display. Respond
// only to this process's dialog with the exact per-test title.
func TestWindowsNativeDialogs(t *testing.T) {
	if os.Getenv("YAKKER_DIALOG_QA") != "1" {
		t.Skip("requires private display")
	}
	dir := filepath.Join(t.TempDir(), "音声 café")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "録音.opus")
	if err := os.WriteFile(input, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	u := windows.NewLazySystemDLL("user32.dll")
	find, post := u.NewProc("FindWindowW"), u.NewProc("PostMessageW")
	getItem := u.NewProc("GetDlgItem")
	enabled := u.NewProc("IsWindowEnabled")
	send := u.NewProc("SendMessageW")
	class := u.NewProc("GetClassNameW")
	visible := u.NewProc("IsWindowVisible")
	for _, tc := range []struct {
		kind, path, want string
		backup, cancel   bool
	}{
		{"open", input, input, false, false},
		{"save", filepath.Join(dir, "new.opus"), filepath.Join(dir, "new.opus"), false, false},
		{"save", filepath.Join(dir, "backup.json"), filepath.Join(dir, "backup.json"), true, false},
		{"folder", dir, dir, false, false},
		{"open", input, "", false, true},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			title := fmt.Sprintf("Yakker QA %d %s", os.Getpid(), t.Name())
			caption, err := windows.UTF16PtrFromString(title)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan bool, 1)
			go func() {
				for ctx.Err() == nil {
					h, _, _ := find.Call(0, uintptr(unsafe.Pointer(caption)))
					var pid uint32
					if h != 0 {
						_, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
						if err == nil && pid == uint32(os.Getpid()) {
							time.Sleep(500 * time.Millisecond)
							if tc.cancel {
								cancel()
								done <- true
								return
							}
							// Shell navigation can clear the initial name. Enter the
							// absolute fixture path in the visible filename edit, then
							// activate the real default button once it is enabled.
							var edit uintptr
							enum := windows.NewCallback(func(child, _ uintptr) uintptr {
								var name [64]uint16
								class.Call(child, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
								if windows.UTF16ToString(name[:]) == "Edit" {
									if shown, _, _ := visible.Call(child); shown != 0 {
										edit = child
										return 0
									}
								}
								return 1
							})
							windows.EnumChildWindows(windows.HWND(h), enum, nil)
							if edit != 0 && tc.kind != "save" {
								text, _ := windows.UTF16PtrFromString(tc.path)
								send.Call(edit, 0x000C, 0, uintptr(unsafe.Pointer(text))) // WM_SETTEXT
							}
							for ctx.Err() == nil {
								current, _, _ := find.Call(0, uintptr(unsafe.Pointer(caption)))
								if current != h {
									break
								}
								button, _, _ := getItem.Call(h, 1)
								if button == 0 {
									post.Call(h, 0x111, 1, 0) // Wine's classic dialog
								} else if ok, _, _ := enabled.Call(button); ok != 0 {
									post.Call(button, 0x00F5, 0, 0) // BM_CLICK
								}
								time.Sleep(400 * time.Millisecond)
							}
							done <- true
							return
						}
					}
					time.Sleep(40 * time.Millisecond)
				}
				done <- false
			}()
			path, err := choose(ctx, tc.kind, title, tc.path, tc.backup)
			cancel()
			if !<-done {
				t.Fatalf("dialog did not appear: %v", err)
			}
			if tc.cancel && errors.Is(err, context.Canceled) {
				return
			}
			if err != nil || path != tc.want {
				t.Fatalf("got %q %v, want %q", path, err, tc.want)
			}
			if tc.kind == "save" {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("picker created a file")
				}
			}
		})
	}
}

func TestWindowsExplorerReveal(t *testing.T) {
	if os.Getenv("YAKKER_REVEAL_QA") != "1" {
		t.Skip("requires private desktop with Explorer")
	}
	path := filepath.Join(t.TempDir(), "clip café.opus")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := showInFolder(t.Context(), path); err != nil {
		t.Fatal(err)
	}
}
