//go:build gio && !ios && !yakker_portable

package main

/*
#include <mach/mach.h>

// phys_footprint is the kernel's charge to this task. Unlike summed RSS,
// it does not count every shared framework mapping as private memory.
static uint64_t yakker_footprint(void) {
    task_vm_info_data_t info = {0};
    mach_msg_type_number_t count = TASK_VM_INFO_COUNT;
    if (task_info(mach_task_self(), TASK_VM_INFO, (task_info_t)&info, &count) != KERN_SUCCESS
        || count < TASK_VM_INFO_REV1_COUNT) return 0;
    return info.phys_footprint;
}
*/
import "C"

import (
	"fmt"
	"os"
	"time"
)

// Only entered from the isolated -bench -null -data -stream harness.
// Drive real menu items, including close during streaming and restoration.
// A missing acknowledgement must fail CI instead of reporting idle numbers.
func (p *panel) exerciseBackground() {
	stage := func(name string, ok func() bool) {
		deadline := time.Now().Add(12 * time.Second)
		for {
			p.ui.Lock()
			ready := ok()
			p.ui.Unlock()
			if ready {
				if name != "" {
					fmt.Fprintln(os.Stderr, "MACQA", name)
				}
				return
			}
			if time.Now().After(deadline) {
				fmt.Fprintln(os.Stderr, "Mac benchmark timed out", name)
				os.Exit(1)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	measure := func(phase string, duration time.Duration) {
		time.Sleep(duration)
		if bytes := C.yakker_footprint(); bytes != 0 {
			fmt.Fprintf(os.Stderr, "MACFOOTPRINT %s owner_mib=%.2f\n", phase, float64(bytes)/(1<<20))
		}
	}
	stage("", func() bool { return p.guiPID != 0 })
	macExercise(2)
	stage("visible", func() bool { return p.active() && !p.hidden && p.read().played > sampleRate })
	measure("visible", 12*time.Second)
	macExercise(1)
	stage("hidden", func() bool { return p.hidden && p.windowPipe == nil })
	measure("hidden", 11*time.Second)
	macExercise(7)
	stage("recording", func() bool { return p.hidden && p.mac.last.ActiveCount == 1 })
	capture := 12 * time.Second
	if os.Getenv("YAKKER_DESKTOP_SOAK") == "1" {
		capture = 35 * time.Minute
	}
	measure("recording", capture)
	// Leave the capture running while the harness kills and replaces the window.
	macExercise(1)
	stage("restored", func() bool { return !p.hidden && p.guiPID != 0 })
	time.Sleep(10 * time.Second)
	fmt.Fprintln(os.Stderr, "MACQA crash")
	stage("", func() bool { return p.hidden && p.windowPipe == nil })
	macExercise(1)
	stage("recovered", func() bool { return !p.hidden && p.guiPID != 0 && p.mac.last.ActiveCount == 1 })
	time.Sleep(8 * time.Second)
	macExercise(7)
	stage("", func() bool { return p.mac.last.ActiveCount == 0 })
	// Recheck actual menu commands after recovery and window restoration.
	macExercise(6)
	stage("", func() bool { return p.muted })
	macExercise(6)
	stage("", func() bool { return !p.muted })
	macExercise(2)
	stage("", func() bool { return p.paused })
	macExercise(2)
	stage("", func() bool { return !p.paused })
	macExercise(1)
	stage("", func() bool { return p.hidden && p.windowPipe == nil })
	fmt.Fprintln(os.Stderr, "MACQA quit")
	macExercise(8)
}
