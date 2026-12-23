//go:build !windows

package daemon

import (
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func listen(path string) (net.Listener, error) {
	os.Remove(path)
	l, e := net.Listen("unix", path)
	if e == nil {
		e = os.Chmod(path, 0600)
		if e != nil {
			l.Close()
		}
	}
	return l, e
}
func dial(path string) (net.Conn, error) { return net.DialTimeout("unix", path, time.Second) }
func detached(cmd *exec.Cmd)             { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
