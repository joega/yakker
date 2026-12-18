//go:build gio && !ios && !yakker_portable

package main

/*
#cgo LDFLAGS: -framework MediaPlayer
#import <MediaPlayer/MediaPlayer.h>
#import <dispatch/dispatch.h>
#include <stdlib.h>

extern int yakkerRemoteCommand(unsigned long long session, int index);
typedef MPRemoteCommandHandlerStatus (^YakkerRemoteHandler)(MPRemoteCommandEvent *);

// All command registration and Now Playing changes run on AppKit's main
// queue. MediaPlayer may invoke a block on another queue after removal.
static NSArray<MPRemoteCommand *> *yakkerCommands;
static id yakkerTokens[6];
static YakkerRemoteHandler yakkerHandlers[6];

static void yakker_remote_start(unsigned long long session) {
    MPRemoteCommandCenter *c = MPRemoteCommandCenter.sharedCommandCenter;
    yakkerCommands = @[c.togglePlayPauseCommand, c.playCommand, c.pauseCommand,
                        c.stopCommand, c.previousTrackCommand, c.nextTrackCommand];
    for (int i = 0; i < yakkerCommands.count; i++) {
        yakkerHandlers[i] = ^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
            return yakkerRemoteCommand(session, i) ? MPRemoteCommandHandlerStatusSuccess
                                                   : MPRemoteCommandHandlerStatusCommandFailed;
        };
        yakkerTokens[i] = [yakkerCommands[i] addTargetWithHandler:yakkerHandlers[i]];
        yakkerCommands[i].enabled = YES;
    }
}

static void yakker_remote_stop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        for (int i = 0; i < yakkerCommands.count; i++) {
            yakkerCommands[i].enabled = NO;
            if (yakkerTokens[i]) [yakkerCommands[i] removeTarget:yakkerTokens[i]];
            yakkerTokens[i] = nil;
            yakkerHandlers[i] = nil;
        }
        yakkerCommands = nil;
        MPNowPlayingInfoCenter *info = MPNowPlayingInfoCenter.defaultCenter;
        info.playbackState = MPNowPlayingPlaybackStateStopped;
        info.nowPlayingInfo = nil;
    });
}

static void yakker_remote_update(unsigned long long session, const char *title,
                                 const char *artist, double rate, double position,
                                 double duration) {
    @autoreleasepool {
        NSString *name = [NSString stringWithUTF8String:title] ?: @"Yakker";
        NSString *station = [NSString stringWithUTF8String:artist] ?: @"Yakker";
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!yakkerCommands) yakker_remote_start(session);
            NSMutableDictionary *meta = [@{MPMediaItemPropertyTitle:name,
                MPMediaItemPropertyArtist:station, MPNowPlayingInfoPropertyPlaybackRate:@(rate),
                MPNowPlayingInfoPropertyIsLiveStream:@(duration <= 0)} mutableCopy];
            if (duration > 0) {
                meta[MPMediaItemPropertyPlaybackDuration] = @(duration);
                meta[MPNowPlayingInfoPropertyElapsedPlaybackTime] = @(position);
            }
            MPNowPlayingInfoCenter *info = MPNowPlayingInfoCenter.defaultCenter;
            info.nowPlayingInfo = meta;
            info.playbackState = rate > 0 ? MPNowPlayingPlaybackStatePlaying
                                          : MPNowPlayingPlaybackStatePaused;
        });
    }
}

// The native test invokes the exact registered block without generating a
// system-wide key press. Its synchronous hop also drains prior updates.
static int yakker_remote_exercise(int index) {
    __block int result = 0;
    dispatch_sync(dispatch_get_main_queue(), ^{
        if (index >= 0 && index < yakkerCommands.count && yakkerTokens[index] &&
            yakkerCommands[index].enabled && yakkerHandlers[index]) {
            result = yakkerHandlers[index](nil) == MPRemoteCommandHandlerStatusSuccess;
        }
    });
    return result;
}
*/
import "C"

import (
	"time"
	"unsafe"
)

type macKeys struct {
	dispatch  func(string)
	active    *macCommandTarget
	last      mediaState
	published time.Time
}

func newMacKeys(dispatch func(string)) *macKeys {
	return &macKeys{dispatch: dispatch}
}

// macOS interpolates the saved timeline at the supplied playback rate.
// Don't cross into Cocoa for normal frame progress or a growing rewind ring.
func (k *macKeys) changed(s mediaState, now time.Time) bool {
	prev := k.last
	if prev.key != s.key || prev.title != s.title || prev.station != s.station ||
		prev.saved != s.saved || prev.paused != s.paused || prev.speed != s.speed {
		return true
	}
	if !s.saved {
		return false
	}
	expected := prev.position
	if !s.paused {
		expected += int64(float64(now.Sub(k.published).Microseconds()) * s.speed)
	}
	return prev.length != s.length || s.position < expected-750000 || s.position > expected+750000
}

func (k *macKeys) update(s mediaState) {
	if !s.playing || !s.canChange {
		k.close()
		return
	}
	now := time.Now()
	if k.active == nil {
		k.active = &macCommandTarget{macCommandGeneration.Add(1), k.dispatch}
		macCommandOwner.Store(k.active)
	} else if !k.changed(s, now) {
		return
	}
	k.last, k.published = s, now
	artist, rate, duration := s.station, s.speed, int64(0)
	if s.saved {
		artist, duration = "Yakker", s.length
	}
	if s.paused {
		rate = 0
	}
	title, by := C.CString(s.title), C.CString(artist)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(by))
	C.yakker_remote_update(C.ulonglong(k.active.id), title, by, C.double(rate),
		C.double(s.position)/1e6, C.double(duration)/1e6)
}

func (k *macKeys) close() {
	if k.active != nil && macCommandOwner.CompareAndSwap(k.active, nil) {
		C.yakker_remote_stop()
	}
	k.active = nil
}

func exerciseMacCommand(index int) bool {
	return C.yakker_remote_exercise(C.int(index)) != 0
}
