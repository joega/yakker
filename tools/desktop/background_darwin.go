//go:build gio && !ios && !yakker_portable

package main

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
	macExercise(2)
	stage("visible", func() bool { return p.active() && !p.hidden && p.read().played > sampleRate })
	time.Sleep(12 * time.Second)
	macCloseWindow()
	stage("hidden", func() bool { return p.hidden && p.appHidden })
	time.Sleep(11 * time.Second)
	macExercise(7)
	stage("recording", func() bool { return p.hidden && p.mac.last.ActiveCount == 1 })
	time.Sleep(12 * time.Second)
	macExercise(7)
	stage("", func() bool { return p.hidden && p.mac.last.ActiveCount == 0 })
	macExercise(1)
	stage("restored", func() bool { return !p.hidden && !p.appHidden && time.Since(p.lastFrame) < time.Second })
	time.Sleep(10 * time.Second)
	// Recheck actual menu commands after recovery and window restoration.
	macExercise(6)
	stage("", func() bool { return p.muted })
	macExercise(6)
	stage("", func() bool { return !p.muted })
	macExercise(2)
	stage("", func() bool { return p.paused })
	macExercise(2)
	stage("", func() bool { return !p.paused })
	fmt.Fprintln(os.Stderr, "MACQA quit")
	macExercise(8)
}
