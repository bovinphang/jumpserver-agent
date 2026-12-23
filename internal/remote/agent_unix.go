//go:build !windows

package remote

import (
	"context"
	"net"
	"os"
)

func openAgent(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", os.Getenv("SSH_AUTH_SOCK"))
}
