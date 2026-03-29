package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/executor"
	"os/exec"
)

func buildSSHCmd(host db.Host) *exec.Cmd {
	return executor.ConnectCmd(host)
}

func sshCmdString(host db.Host) string {
	s := "ssh"
	if host.Port != 22 {
		s += fmt.Sprintf(" -p %d", host.Port)
	}
	if host.IdentityKey != "" {
		s += " -i " + host.IdentityKey
	}
	if host.ProxyJump != "" {
		s += " -J " + host.ProxyJump
	}
	s += fmt.Sprintf(" %s@%s", host.Username, host.Hostname)
	return s
}

func copyToClipboard(text string) error {
	// Try xclip first, then xsel, then pbcopy (macOS)
	for _, cmd := range [][]string{
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
		{"pbcopy"},
	} {
		path, err := exec.LookPath(cmd[0])
		if err != nil {
			continue
		}
		c := exec.Command(path, cmd[1:]...)
		c.Stdin = nil
		pipe, err := c.StdinPipe()
		if err != nil {
			continue
		}
		if err := c.Start(); err != nil {
			continue
		}
		pipe.Write([]byte(text))
		pipe.Close()
		return c.Wait()
	}
	return fmt.Errorf("no clipboard tool available")
}
