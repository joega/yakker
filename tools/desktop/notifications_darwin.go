//go:build gio && !ios && !yakker_portable

package main

/*
#cgo LDFLAGS: -framework UserNotifications
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#import <dispatch/dispatch.h>
#include <stdlib.h>

// Keep alerts visible when Yakker is the active application, too.
@interface YakkerAlertDelegate : NSObject<UNUserNotificationCenterDelegate>
@end
@implementation YakkerAlertDelegate
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
    done(UNNotificationPresentationOptionAlert);
}
@end

static UNUserNotificationCenter *yakker_notice_center(void) {
    // Unbundled go test binaries must never initialize the notification center.
    if (!NSBundle.mainBundle.bundleIdentifier.length) return nil;
    static UNUserNotificationCenter *center;
    static YakkerAlertDelegate *delegate;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        center = UNUserNotificationCenter.currentNotificationCenter;
        delegate = [YakkerAlertDelegate new];
        center.delegate = delegate;
    });
    return center;
}

// Called only by a worker on a direct user gesture. A late completion
// retains its own semaphore and never touches a Go pointer.
static int yakker_request_alerts(void) {
    @autoreleasepool {
        UNUserNotificationCenter *center = yakker_notice_center();
        if (!center) return -1;
        dispatch_semaphore_t done = dispatch_semaphore_create(0);
        __block int result = 0;
        [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert
              completionHandler:^(BOOL granted, NSError *error) {
                  result = error ? -1 : (granted ? 1 : 0);
                  dispatch_semaphore_signal(done);
              }];
        if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 120*NSEC_PER_SEC))) return -1;
        return result;
    }
}

static int yakker_notice(const char *title, const char *body, int deliver) {
    @autoreleasepool {
        UNMutableNotificationContent *content = [UNMutableNotificationContent new];
        content.title = [NSString stringWithUTF8String:title];
        content.body = [NSString stringWithUTF8String:body];
        UNNotificationRequest *req = [UNNotificationRequest
            requestWithIdentifier:NSUUID.UUID.UUIDString content:content trigger:nil];
        if (!req || !req.content.title.length) return 0;
        if (deliver) {
            dispatch_async(dispatch_get_main_queue(), ^{
                [yakker_notice_center() addNotificationRequest:req withCompletionHandler:^(NSError *error) {
                    if (error) NSLog(@"Yakker recording alert failed: %@", error.localizedDescription);
                }];
            });
        }
        return 1;
    }
}
*/
import "C"

import (
	"unsafe"

	"github.com/joega/yakker/internal/recording"
)

func init() {
	alertsActive = func(p *panel) bool { return p.AlertsEnabled && !p.Quiet }
	toggleAlerts = func(p *panel) {
		if alertsActive(p) {
			setMacAlerts(p, false)
			return
		}
		if *bench || p.alertsPending {
			return
		}
		p.alertsPending = true
		p.status = "Checking notification permission…"
		go func() {
			result := C.yakker_request_alerts()
			p.post(func() {
				p.alertsPending = false
				switch result {
				case 1:
					setMacAlerts(p, true)
				case 0:
					p.status = "Allow Yakker in System Settings → Notifications"
				default:
					p.status = "Could not request notifications. Open Yakker.app and try again."
				}
			})
		}()
	}
}

func setMacAlerts(p *panel, enabled bool) {
	old, quiet := p.AlertsEnabled, p.Quiet
	p.AlertsEnabled, p.Quiet = enabled, !enabled
	if err := p.savePreferences(); err != nil {
		p.AlertsEnabled, p.Quiet = old, quiet
		p.check(err)
		return
	}
	p.status = ""
}

// The menu already snapshots the owner under the UI lock, even when the
// window is hidden. Reuse that transition instead of starting another poller.
func postMacNotices(p *panel, last, next recording.Snapshot) {
	for _, msg := range macRecordingUpdates(p, last, next, *bench) {
		macNoticeRequest(msg, true)
	}
}

func macRecordingUpdates(p *panel, last, next recording.Snapshot, benchmark bool) []notice {
	if benchmark || !alertsActive(p) {
		return nil
	}
	return updates(last, next, p.preferences)
}

func macNoticeRequest(msg notice, deliver bool) bool {
	title, body := C.CString(msg.title), C.CString(msg.body)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(body))
	var send C.int
	if deliver {
		send = 1
	}
	return C.yakker_notice(title, body, send) != 0
}
