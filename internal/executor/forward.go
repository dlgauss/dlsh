package executor

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"os/exec"
)

// ForwardCmd builds an ssh port forwarding command.
func ForwardCmd(host db.Host, fwd db.PortForward) *exec.Cmd {
	localBind := fmt.Sprintf("%d:%s:%d", fwd.LocalPort, fwd.RemoteHost, fwd.RemotePort)

	var args []string
	args = append(args, "-N", "-L", localBind)

	if host.Port != 22 {
		args = append(args, "-p", fmt.Sprintf("%d", host.Port))
	}
	if host.IdentityKey != "" {
		args = append(args, "-i", host.IdentityKey)
	}
	if host.ProxyJump != "" {
		args = append(args, "-J", host.ProxyJump)
	}

	args = append(args, fmt.Sprintf("%s@%s", host.Username, host.Hostname))

	return exec.Command("ssh", args...)
}
