//go:build gio && !ios && !yakker_portable

package main

import "C"

//export yakkerMenuAction
func yakkerMenuAction(tag C.int) {
	if tag == 11 || tag == 12 {
		macReady <- tag == 11
		return
	}
	commands := [...]string{"", "visibility", "play", "prev", "next", "stop", "mute", "record", "quit", "unhidden", "hidden", "", "", "show"}
	if m := macOwner.Load(); m != nil && tag > 0 && int(tag) < len(commands) {
		m.enqueue(commands[tag])
	}
}
