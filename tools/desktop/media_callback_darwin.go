//go:build gio && !ios && !yakker_portable

package main

import "C"

import "sync/atomic"

type macCommandTarget struct {
	id       uint64
	dispatch func(string)
}

var macCommandOwner atomic.Pointer[macCommandTarget]
var macCommandGeneration atomic.Uint64

// Keep this order in sync with the MPRemoteCommandCenter bindings.
var macCommands = [...]string{"play", "resume", "pause", "stop", "prev", "next"}

//export yakkerRemoteCommand
func yakkerRemoteCommand(session C.ulonglong, index C.int) C.int {
	target := macCommandOwner.Load()
	if target == nil || target.id != uint64(session) || index < 0 || int(index) >= len(macCommands) {
		return 0
	}
	target.dispatch(macCommands[index])
	return 1
}
