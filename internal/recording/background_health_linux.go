package recording

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

type backgroundUnitStatus struct {
	load, active, result string
}

// Diagnostic returns a fixed code. Unit output, paths, and service journal
// text stay out of diagnostic snapshots and support exports.
func (b Background) Diagnostic(ctx context.Context) string {
	protocol, err := b.Protocol()
	if err != nil {
		return "settings"
	}
	if protocol == 0 {
		return "off"
	}
	if protocol != ServiceProtocol {
		return "incompatible"
	}
	reply, err := b.Client().Request(Request{Action: "snapshot"})
	if err == nil && reply.Snapshot != nil {
		return "running"
	}
	if err == nil || errors.Is(err, ErrServiceProtocol) {
		return "incompatible"
	}
	unit := b.inspectBackgroundUnit(ctx)
	switch {
	case unit.load == "not-found":
		return "missing"
	case unit.load == "masked":
		return "masked"
	case unit.load == "error" || unit.load == "bad-setting":
		return "failed"
	case unit.active == "activating" || unit.active == "reloading":
		return "starting"
	case unit.active == "failed" || unit.result != "" && unit.result != "success":
		return "failed"
	case unit.active == "inactive":
		return "stopped"
	default:
		return "unreachable"
	}
}

func (b Background) inspectBackgroundUnit(ctx context.Context) backgroundUnitStatus {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", "--user", "--no-ask-password", "show",
		"--property=LoadState,ActiveState,Result", b.unitName())
	cmd.WaitDelay = 250 * time.Millisecond
	var output limitedBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil || output.overflow {
		return backgroundUnitStatus{}
	}
	var state backgroundUnitStatus
	for _, line := range strings.Split(output.String(), "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "LoadState":
			state.load = value
		case "ActiveState":
			state.active = value
		case "Result":
			state.result = value
		}
	}
	return state
}
