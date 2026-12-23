package remote

import (
	"context"
	"github.com/Microsoft/go-winio"
	"net"
)

func openAgent(ctx context.Context) (net.Conn, error) {
	return winio.DialPipeContext(ctx, `\\.\pipe\openssh-ssh-agent`)
}
