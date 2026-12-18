//go:build gio && !ios && !yakker_portable

package main

/*
#import <AppKit/AppKit.h>
#include <stdlib.h>
extern void yakkerMenuAction(int);

@interface YakkerStatus : NSObject<NSApplicationDelegate>
@property(nonatomic,weak) NSWindow *window;
@property(nonatomic,strong) NSStatusItem *item;
@property(nonatomic,strong) id activity;
@end

// All AppKit access, including this owner, stays on the main queue.
static YakkerStatus *host;
@implementation YakkerStatus
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    yakkerMenuAction(13);
    return NO;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
    yakkerMenuAction(8);
    return NSTerminateCancel;
}
- (void)command:(NSMenuItem *)sender { yakkerMenuAction((int)sender.tag); }
- (void)quit:(id)sender { yakkerMenuAction(8); }
- (void)hidden:(NSNotification *)note { yakkerMenuAction(10); }
- (void)unhidden:(NSNotification *)note { yakkerMenuAction(9); }
@end

static void yakker_bind_window(uintptr_t ref) {
    NSWindow *window = ((__bridge NSView *)(void *)ref).window;
    if (!window) return;
    if (host) {
        host.window = window;
        return;
    }
    host = [YakkerStatus new];
    host.window = window;
    for (NSMenuItem *item in NSApp.mainMenu.itemArray.firstObject.submenu.itemArray) {
        if (item.action == @selector(terminate:)) {
            item.target = host;
            item.action = @selector(quit:);
        }
    }
    [NSNotificationCenter.defaultCenter addObserver:host selector:@selector(unhidden:)
        name:NSApplicationDidUnhideNotification object:NSApp];
    [NSNotificationCenter.defaultCenter addObserver:host selector:@selector(hidden:)
        name:NSApplicationDidHideNotification object:NSApp];
}

// The accessory process never allocates a Gio window or Metal surface.
static int yakker_install(void) {
    host = [YakkerStatus new];
    NSApp.delegate = host;
    host.item = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
    if (!host.item.button) return 0;
    host.item.button.title = @"Y";
    host.item.button.toolTip = @"Yakker";
    NSMenu *menu = [[NSMenu alloc] initWithTitle:@"Yakker"];
    menu.autoenablesItems = NO;
    NSArray *titles = @[@"Yakker", @"Close to menu bar", @"Play", @"Previous station",
                        @"Next station", @"Stop playback", @"Mute", @"Record station", @"Quit Yakker"];
    for (NSInteger i = 0; i < titles.count; ++i) {
        if (i == 1 || i == 2 || i == 7 || i == 8) [menu addItem:NSMenuItem.separatorItem];
        NSMenuItem *item = [menu addItemWithTitle:titles[i] action:@selector(command:) keyEquivalent:@""];
        item.tag = i;
        item.target = host;
        item.enabled = i != 0;
    }
    host.item.menu = menu;
    return 1;
}

static void yakker_main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        dispatch_async(dispatch_get_main_queue(), ^{
            yakkerMenuAction(yakker_install() ? 11 : 12);
        });
        [NSApp run];
    }
}

static int yakker_discard(void) {
    [NSApp unhide:nil];
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"Discard unsaved edits and close the window?";
    [alert addButtonWithTitle:@"Keep editing"];
    [alert addButtonWithTitle:@"Discard"];
    return [alert runModal] == NSAlertSecondButtonReturn;
}

static void yakker_status(const char *text, int flags, int count) {
    @autoreleasepool {
        NSString *name = [NSString stringWithUTF8String:text];
        dispatch_async(dispatch_get_main_queue(), ^{
            NSMenu *menu = host.item.menu;
            [menu itemWithTag:0].title = name ?: @"Yakker";
            [menu itemWithTag:1].title = flags&1 ? @"Show Yakker" : @"Close to menu bar";
            [menu itemWithTag:2].title = flags&2 ? @"Pause" : @"Play";
            [menu itemWithTag:3].enabled = [menu itemWithTag:4].enabled = (flags&4)!=0;
            [menu itemWithTag:5].enabled = (flags&8) && (flags&4);
            [menu itemWithTag:6].title = flags&16 ? @"Unmute" : @"Mute";
            [menu itemWithTag:7].title = flags&32 ? @"Stop recording station" : @"Record station";
            host.item.button.title = count ? [NSString stringWithFormat:@"Y ● %d",count] : @"Y";
            host.item.button.toolTip = [@"Yakker • " stringByAppendingString:name ?: @""];
            if ((flags&8) || count) {
                if (!host.activity) host.activity = [NSProcessInfo.processInfo
                    beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
                    reason:@"Yakker audio streaming"];
            } else if (host.activity) {
                [NSProcessInfo.processInfo endActivity:host.activity];
                host.activity = nil;
            }
        });
    }
}

static void yakker_window(int mode) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *w = host.window;
        if (mode == 1) {
            [NSApp unhide:nil];
            [NSApp activateIgnoringOtherApps:YES];
            if (w.miniaturized) [w deminiaturize:nil];
            [w makeKeyAndOrderFront:nil];
        } else [w performClose:nil];
    });
}

// Benchmark through AppKit rather than calling the Go command handler directly.
static void yakker_exercise(int tag) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenu *menu = host.item.menu;
        if (tag < 0) {
            menu = NSApp.mainMenu.itemArray.firstObject.submenu;
            for (NSMenuItem *item in menu.itemArray) {
                if (item.action == @selector(quit:)) {
                    [menu performActionForItemAtIndex:[menu indexOfItem:item]];
                    break;
                }
            }
        } else if (menu) {
            NSInteger i = [menu indexOfItemWithTag:tag];
            if (i >= 0) [menu performActionForItemAtIndex:i];
        }
    });
}
*/
import "C"

import (
	"os"
	"unsafe"

	"github.com/joega/yakker/internal/recording"
)

type macDisplay struct {
	title        string
	flags, count int
}

type macMedia struct {
	p       *panel
	keys    *macKeys
	last    recording.Snapshot
	display macDisplay
}

func startMedia(p *panel) mediaPublisher {
	m := &macMedia{p: p}
	p.mac = m
	macOwner.Store(m)
	if p.remote != nil {
		p.menuReady = true
		p.qaStarted = *bench && os.Getenv("YAKKER_MAC_BACKGROUND_QA") == "1"
		if p.qaStarted {
			p.exercise.phase = -1
		}
		return nil
	}
	p.wake = make(chan struct{}, 1)
	m.last = p.r.manager.NoticeSnapshot(nil)
	m.keys = newMacKeys(m.enqueue)
	return m
}

func (m *macMedia) enqueue(cmd string) {
	select {
	case m.p.events <- func() { m.dispatch(cmd) }:
	default:
	}
}

func (m *macMedia) dispatch(cmd string) {
	p := m.p
	if p.quitting {
		return
	}
	if p.remote != nil {
		switch cmd {
		case "quit":
			p.quitting = true
			macCloseWindow()
		case "hidden", "unhidden":
			p.hidden = cmd == "hidden"
			p.check(p.control(cmd))
		}
		return
	}
	// A native action may already be queued as an editor takes focus.
	if p.editingCut && (cmd == "prev" || cmd == "next" || cmd == "stop") {
		return
	}
	switch cmd {
	case "visibility":
		if p.hidden || p.appHidden {
			p.showWindow()
		} else {
			p.requestClose(false)
		}
	case "show":
		p.showWindow()
	case "play":
		p.check(p.toggle())
	case "prev":
		p.stepStation(-1)
	case "next":
		p.stepStation(1)
	case "pause":
		p.setPlaying(false)
	case "resume":
		p.setPlaying(true)
	case "stop":
		p.stopAudio()
	case "mute":
		p.mute()
	case "record":
		if err := p.record(); err != nil {
			p.check(err)
			p.showWindow()
		}
	case "quit":
		p.requestClose(true)
	}
}

func (m *macMedia) update(s mediaState) {
	p := m.p
	s.canChange = s.canChange && !p.editingCut
	m.keys.update(s)
	next := p.r.manager.NoticeSnapshot(&m.last)
	if next.Recordings != nil {
		postMacNotices(p, m.last, next)
		m.last = next
	}
	if !p.menuReady {
		return
	}
	d := macDisplay{title: s.station, count: next.ActiveCount}
	if s.saved {
		d.title = s.title + " • Radio: " + s.station
	}
	if p.hidden || p.appHidden {
		d.flags |= 1
	}
	if s.playing && !s.paused {
		d.flags |= 2
	}
	if s.canChange {
		d.flags |= 4
	}
	if s.playing {
		d.flags |= 8
	}
	if p.muted {
		d.flags |= 16
	}
	if next.ActiveCount > 0 {
		for _, r := range m.last.Recordings {
			if r.Status == "recording" && r.StationID == p.r.current.ID {
				d.flags |= 32
				break
			}
		}
	}
	if d != m.display {
		name := C.CString(d.title)
		C.yakker_status(name, C.int(d.flags), C.int(d.count))
		C.free(unsafe.Pointer(name))
		m.display = d
	}
}
func (m *macMedia) close() {
	macOwner.CompareAndSwap(m, nil)
	m.keys.close()
}

func bindMacWindow(view uintptr) { C.yakker_bind_window(C.uintptr_t(view)) }
func runMacOwner()               { C.yakker_main() }
func confirmMacDiscard() bool    { return C.yakker_discard() != 0 }
func macExercise(tag int)        { C.yakker_exercise(C.int(tag)) }
func macCloseWindow()            { C.yakker_window(2) }
func macShowWindow()             { C.yakker_window(1) }
