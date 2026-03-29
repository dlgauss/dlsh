package executor

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"os/exec"
)

// SCPCmd builds an scp command for file transfer.
func SCPCmd(host db.Host, remotePath, localPath string, download bool) *exec.Cmd {
	var args []string

	if host.Port != 22 {
		args = append(args, "-P", fmt.Sprintf("%d", host.Port))
	}
	if host.IdentityKey != "" {
		args = append(args, "-i", host.IdentityKey)
	}

	remote := fmt.Sprintf("%s@%s:%s", host.Username, host.Hostname, remotePath)

	if download {
		args = append(args, remote, localPath)
	} else {
		args = append(args, localPath, remote)
	}

	return exec.Command("scp", args...)
}

// RunSCP runs an SCP command and waits for completion.
func RunSCP(host db.Host, remotePath, localPath string, download bool) error {
	cmd := SCPCmd(host, remotePath, localPath, download)
	return cmd.Run()
}
