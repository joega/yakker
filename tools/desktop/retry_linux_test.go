//go:build gio && !yakker_portable

package main

import (
	"strings"
	"testing"
)

func TestWidgetRetryDuringBackoff(t *testing.T) {
	checkRetry(t, func(t *testing.T, p *panel) {
		out := map[string]any{}
		p.widgetState(out)
		if out["state"] != "retrying" || !strings.Contains(widgetString(out, "error"), "MP3") {
			t.Fatal(out["state"], out["error"])
		}
		if err := p.widgetAction(map[string]any{"action": "play"}, out); err != nil {
			t.Fatal(err)
		}
	})
}
