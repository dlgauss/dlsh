package executor

import (
	"github.com/dlgauss/dlsh/internal/db"
	"strings"
	"testing"
)

func TestSCPCmdDownload(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"}
	cmd := SCPCmd(host, "/var/log/app.log", "./app.log", true)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "user@10.0.0.1:/var/log/app.log") {
		t.Errorf("expected remote source in download, got %q", args)
	}
	if !strings.Contains(args, "./app.log") {
		t.Errorf("expected local destination, got %q", args)
	}
}

func TestSCPCmdUpload(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user"}
	cmd := SCPCmd(host, "/etc/config.yaml", "./config.yaml", false)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "user@10.0.0.1:/etc/config.yaml") {
		t.Errorf("expected remote destination in upload, got %q", args)
	}
	if !strings.Contains(args, "./config.yaml") {
		t.Errorf("expected local source, got %q", args)
	}
}

func TestSCPCmdCustomPort(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 2222, Username: "user"}
	cmd := SCPCmd(host, "/tmp/file", "./file", true)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "-P 2222") {
		t.Errorf("expected -P for custom port, got %q", args)
	}
}

func TestSCPCmdIdentityKey(t *testing.T) {
	host := db.Host{Hostname: "10.0.0.1", Port: 22, Username: "user", IdentityKey: "~/.ssh/key"}
	cmd := SCPCmd(host, "/tmp/file", "./file", true)
	args := strings.Join(cmd.Args, " ")

	if !strings.Contains(args, "-i ~/.ssh/key") {
		t.Errorf("expected -i flag, got %q", args)
	}
}
