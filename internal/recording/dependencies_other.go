//go:build !linux

package recording

import "context"

func checkDependencies(context.Context, string, string) string {
	return "External capture is unsupported on this platform"
}
