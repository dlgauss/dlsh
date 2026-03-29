package executor

import (
	"github.com/dlgauss/dlsh/internal/db"
	"strings"
	"testing"
)

func TestConnectCmd(t *testing.T) {
	tests := []struct {
		name string
		host db.Host
		want []string // expected substrings in the full command
	}{
		{
			name: "basic",
			host: db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"},
			want: []string{"ssh", "user@10.0.0.1"},
		},
		{
			name: "custom port",
			host: db.Host{Hostname: "10.0.0.1", Port: 2222, Username: "user"},
			want: []string{"-p", "2222"},
		},
		{
			name: "identity key",
			host: db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user", IdentityKey: "~/.ssh/id_ed25519"},
			want: []string{"-i", "~/.ssh/id_ed25519"},
		},
		{
			name: "proxy jump",
			host: db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user", ProxyJump: "bastion"},
			want: []string{"-J", "bastion"},
		},
		{
			name: "all options",
			host: db.Host{Hostname: "10.0.0.1", Port: 2222, Username: "admin", IdentityKey: "~/.ssh/key", ProxyJump: "jump"},
			want: []string{"-p", "2222", "-i", "~/.ssh/key", "-J", "jump", "admin@10.0.0.1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := ConnectCmd(tt.host)
			args := strings.Join(cmd.Args, " ")
			for _, w := range tt.want {
				if !strings.Contains(args, w) {
					t.Errorf("expected %q in command %q", w, args)
				}
			}
		})
	}
}

func TestConnectCmdDefaultPort(t *testing.T) {
	cmd := ConnectCmd(db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"})
	args := strings.Join(cmd.Args, " ")
	if strings.Contains(args, "-p") {
		t.Errorf("default port 22 should not produce -p flag, got %q", args)
	}
}
