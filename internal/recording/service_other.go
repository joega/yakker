//go:build !linux

package recording

import (
	"context"
	"net"
)

// Never connect to a recorder without a platform-specific peer identity
// check. Foreground use of the in-process backend does not require IPC.
func BackgroundSupported() bool                        { return false }
func NewServiceClient(dataDir string) ServiceClient    { return ServiceClient{DataDir: dataDir} }
func (ServiceClient) connect() (net.Conn, error)       { return nil, ErrServiceUnsupported }
func (Background) Serve(context.Context, Config) error { return ErrServiceUnsupported }
func (Background) ServeObserved(context.Context, Config, func(*Manager) func()) error {
	return ErrServiceUnsupported
}
func (*Manager) Serve(context.Context, string) error { return ErrServiceUnsupported }
