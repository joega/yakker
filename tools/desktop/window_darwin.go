//go:build gio && !ios && !yakker_portable

package main

/*
#import <AppKit/AppKit.h>

// Gio installs terminate: for Quit. Let its single window deliver the
// usual DestroyEvent so Go can drain recording jobs before process exit.
static void yakker_bind_quit(uintptr_t view) {
    NSWindow *window = ((__bridge NSView *)(void *)view).window;
    if (!window) return;
    for (NSMenuItem *item in NSApp.mainMenu.itemArray.firstObject.submenu.itemArray) {
        if (item.action == @selector(terminate:)) {
            item.target = window;
            item.action = @selector(performClose:);
        }
    }
}

// Queue the actual menu action after Gio has finished the current frame.
static void yakker_benchmark_quit(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenu *menu = NSApp.mainMenu.itemArray.firstObject.submenu;
        for (NSMenuItem *item in menu.itemArray) {
            if (item.action == @selector(performClose:)) {
                [menu performActionForItemAtIndex:[menu indexOfItem:item]];
                break;
            }
        }
    });
}
*/
import "C"

import (
	"os"

	"gioui.org/app"
)

func (p *panel) hostEvent(event any) {
	if e, ok := event.(app.AppKitViewEvent); ok && e.Valid() {
		p.w.Run(func() { C.yakker_bind_quit(C.uintptr_t(e.View)) })
	}
}

func init() {
	if os.Getenv("YAKKER_MAC_BENCH_QUIT") == "1" {
		benchmarkQuit = func(*app.Window) { C.yakker_benchmark_quit() }
	}
}
