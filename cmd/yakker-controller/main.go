// Yakker Controller is the shell-owned mpv controller. Its only protocol is JSON lines.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/joega/yakker/internal/radio"
	"github.com/joega/yakker/internal/recording"
)

func main() {
	syscall.Umask(0077)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer cancel()
	if len(os.Args) >= 2 && os.Args[1] == "--background" {
		if err := recording.ManageBackground(ctx, os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "yakker-recording:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--recording-service" {
		dir, err := recording.DataDirectory(os.Args[2])
		if err == nil {
			err = (recording.Background{DataDir: dir}).Serve(ctx, recording.Config{})
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "yakker-recording:", err)
			os.Exit(1)
		}
		return
	}
	// Linux parent-death signals belong to the spawning OS thread. Keep that
	// thread alive for the entire helper/player lifecycle.
	runtime.LockOSThread()
	err := radio.ParentGuard()
	if err == nil {
		err = radio.Run(ctx, radio.Config{}, os.Stdin, os.Stdout, os.Stderr)
	}
	if err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"state": "error", "wanted": false, "error": err.Error()})
		fmt.Fprintln(os.Stderr, "yakker-controller:", err)
		os.Exit(1)
	}
}
