package main

// #include "miniaudio.h"
import "C"

import (
	"runtime"

	"github.com/gen2brain/malgo"
)

// Keep native driver selection out of the playback and device recovery loops.
// All supported hosts use a real output backend unless -null was requested.
func outputBackends(null bool) []malgo.Backend {
	if null {
		// The pinned malgo enum omits ma_backend_custom before ma_backend_null.
		// Use the linked header's value so tests never select a real device.
		return []malgo.Backend{malgo.Backend(C.ma_backend_null)}
	}
	return nativeBackends(runtime.GOOS)
}

func nativeBackends(goos string) []malgo.Backend {
	switch goos {
	case "linux":
		// Pulse also covers PipeWire's Pulse server on Omarchy.
		return []malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}
	case "darwin":
		return []malgo.Backend{malgo.BackendCoreaudio}
	case "windows":
		return []malgo.Backend{malgo.BackendWasapi, malgo.BackendDsound, malgo.BackendWinmm}
	default:
		return nil // Let miniaudio choose on other hosts.
	}
}
