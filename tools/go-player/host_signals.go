package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Go maps console interrupts and Windows console close/logoff/shutdown
// notifications to these same signals. Keep CLI and recorder teardown aligned.
func shutdownContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}
