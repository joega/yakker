//go:build !linux

package recording

import "context"

// Keep the opt-in preferences readable. Never register a login service,
// replace its executable or transfer the index to an unsupported host.
func (Background) EnableCurrent(context.Context, *Manager) error  { return ErrServiceUnsupported }
func (Background) Enable(context.Context, *Manager, string) error { return ErrServiceUnsupported }
func (Background) Start(context.Context) error                    { return ErrServiceUnsupported }
func (Background) Disable(context.Context) error                  { return ErrServiceUnsupported }
func (Background) Refresh(context.Context, string) error          { return ErrServiceUnsupported }
func (Background) Diagnostic(context.Context) string              { return "unsupported" }
func ControllerDigest() (string, error)                           { return "", ErrServiceUnsupported }
