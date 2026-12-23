package daemon

import (
	"crypto/sha256"
	"fmt"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"os/exec"
	"syscall"
	"time"
)

func pipePath(path string) string { return fmt.Sprintf(`\\.\pipe\jsa-%x`, sha256.Sum256([]byte(path))) }
func listen(path string) (net.Listener, error) {
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return nil, e
	}
	return winio.ListenPipe(pipePath(path), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + u.User.Sid.String() + ")"})
}
func dial(path string) (net.Conn, error) { t := time.Second; return winio.DialPipe(pipePath(path), &t) }
func detached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}
