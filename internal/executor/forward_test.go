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

func TestForwardCmdBindAddress(t *testing.T) {
	host := db.Host{Hostname: "203.0.113.10", Port: 2222, Username: "ubuntu"}
	fwd := db.PortForward{BindAddress: "0.0.0.0", LocalPort: 7432, RemoteHost: "127.0.0.1", RemotePort: 7432}

	args := strings.Join(ForwardCmd(host, fwd).Args, " ")
	if !strings.Contains(args, "-L 0.0.0.0:7432:127.0.0.1:7432") {
		t.Errorf("expected bind address in -L, got %q", args)
	}
}

func TestTunnelArgsAreUnattended(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"}
	fwd := db.PortForward{BindAddress: "127.0.0.1", LocalPort: 1, RemoteHost: "127.0.0.1", RemotePort: 1}

	args := TunnelArgs(host, fwd)
	joined := strings.Join(args, " ")
	for _, want := range []string{"BatchMode=yes", "ExitOnForwardFailure=yes", "ServerAliveInterval=15", "ControlPath=none"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %s in %q", want, joined)
		}
	}
	if args[len(args)-1] != "user@10.0.0.1" {
		t.Errorf("destination must come last, got %q", joined)
	}
}

func TestParseForwardSpec(t *testing.T) {
	tests := []struct {
		input, bind string
		local       int
		host        string
		remote      int
	}{
		{"7432", "127.0.0.1", 7432, "127.0.0.1", 7432},
		{"0.0.0.0:7432", "0.0.0.0", 7432, "127.0.0.1", 7432},
		{"8080:80", "127.0.0.1", 8080, "127.0.0.1", 80},
		{"8080:db.internal:5432", "127.0.0.1", 8080, "db.internal", 5432},
		{"0.0.0.0:7432:127.0.0.1:7432", "0.0.0.0", 7432, "127.0.0.1", 7432},
		{"  *:80:web:8080 ", "*", 80, "web", 8080},
		{"-L 0.0.0.0:7432:127.0.0.1:7432", "0.0.0.0", 7432, "127.0.0.1", 7432},
		{"ssh -p 2222 -fN -L 0.0.0.0:7432:127.0.0.1:7432 ubuntu@203.0.113.10", "0.0.0.0", 7432, "127.0.0.1", 7432},
	}
	for _, tt := range tests {
		fwd, err := ParseForwardSpec(tt.input)
		if err != nil {
			t.Errorf("%q: %v", tt.input, err)
			continue
		}
		if fwd.BindAddress != tt.bind || fwd.LocalPort != tt.local || fwd.RemoteHost != tt.host || fwd.RemotePort != tt.remote {
			t.Errorf("%q: got %+v", tt.input, fwd)
		}
	}
}

func TestParseForwardSpecErrors(t *testing.T) {
	for _, input := range []string{"", "abc", "0", "70000", "8080:", "8080:host:", ":7432", ":1:h:2", "a:b:c", "1:2:3:4:5", "[::1]:80", "-L", "8080:-oProxyCommand:80"} {
		if fwd, err := ParseForwardSpec(input); err == nil {
			t.Errorf("%q: expected error, got %+v", input, fwd)
		}
	}
}

func TestProbeAddr(t *testing.T) {
	if got := ProbeAddr(db.PortForward{BindAddress: "0.0.0.0", LocalPort: 7432}); got != "127.0.0.1:7432" {
		t.Errorf("got %q", got)
	}
	if got := ProbeAddr(db.PortForward{BindAddress: "192.168.1.1", LocalPort: 80}); got != "192.168.1.1:80" {
		t.Errorf("got %q", got)
	}
}
