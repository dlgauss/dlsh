package executor

import (
	"github.com/dlgauss/dlsh/internal/db"
	"strings"
	"testing"
)

func TestForwardCmd(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"}
	fwd := db.PortForward{Label: "postgres", LocalPort: 5432, RemoteHost: "127.0.0.1", RemotePort: 5432}

	cmd := ForwardCmd(host, fwd)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "-N") {
		t.Errorf("expected -N flag, got %q", args)
	}
	if !strings.Contains(args, "-L 5432:127.0.0.1:5432") {
		t.Errorf("expected -L binding, got %q", args)
	}
	if !strings.Contains(args, "user@10.0.0.1") {
		t.Errorf("expected user@host, got %q", args)
	}
}

func TestForwardCmdCustomPort(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 2222, Username: "user", IdentityKey: "~/.ssh/key"}
	fwd := db.PortForward{Label: "redis", LocalPort: 6379, RemoteHost: "10.0.0.2", RemotePort: 6379}

	cmd := ForwardCmd(host, fwd)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "-p 2222") {
		t.Errorf("expected -p for custom port, got %q", args)
	}
	if !strings.Contains(args, "-i ~/.ssh/key") {
		t.Errorf("expected -i flag, got %q", args)
	}
	if !strings.Contains(args, "-L 6379:10.0.0.2:6379") {
		t.Errorf("expected -L with custom remote host, got %q", args)
	}
}
