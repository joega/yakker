//go:build !windows

package recording

import (
	"os"
	"path/filepath"
	"strings"
)

func hostTimezone(valid func(string) bool) string {
	if p, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, tail, ok := strings.Cut(p, "/zoneinfo/"); ok && valid(tail) {
			return tail
		}
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if tz := strings.TrimSpace(string(b)); valid(tz) {
			return tz
		}
	}
	return "UTC"
}
