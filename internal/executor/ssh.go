// Package executor builds and runs SSH, SCP, and port forwarding commands
// by delegating to the system's ssh and scp binaries.
package executor

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"os"
	"os/exec"
	"syscall"
)

// ConnectCmd returns an *exec.Cmd for an interactive SSH session.
// Used with tea.ExecProcess in the TUI so the TUI resumes after SSH exits.
func ConnectCmd(host db.Host) *exec.Cmd {
	args := buildSSHArgs(host)
	cmd := exec.Command("ssh", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd
}

// ExecSSH replaces the current process with ssh (for CLI mode).
func ExecSSH(host db.Host) error {
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return fmt.Errorf("ssh not found: %w", err)
	}
	args := append([]string{"ssh"}, buildSSHArgs(host)...)
	return syscall.Exec(sshPath, args, os.Environ())
}

func buildSSHArgs(host db.Host) []string {
	var args []string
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
	return args
}
