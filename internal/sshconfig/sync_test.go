package sshconfig

import (
	"github.com/dlgauss/dlsh/internal/db"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testHosts = []db.Host{
	{Name: "prod-api", Hostname: "10.0.1.50", Port: 22, Username: "user", IdentityKey: "~/.ssh/id_ed25519"},
	{Name: "prod-db", Hostname: "10.0.1.51", Port: 5432, Username: "user", IdentityKey: "~/.ssh/id_ed25519"},
}

func TestSyncEmptyConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ".ssh", "config")

	if err := Sync(testHosts, configPath); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(configPath)
	content := string(data)

	if !strings.Contains(content, BeginMarker) {
		t.Fatal("missing begin marker")
	}
	if !strings.Contains(content, EndMarker) {
		t.Fatal("missing end marker")
	}
	if !strings.Contains(content, "Host prod-api") {
		t.Fatal("missing prod-api host")
	}
	if !strings.Contains(content, "Port 5432") {
		t.Fatal("missing non-default port for prod-db")
	}
	// Port 22 should NOT appear (default, omitted)
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "Port 22" {
			t.Fatal("default port 22 should not be emitted")
		}
	}
}

func TestSyncExistingConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")

	existing := "Host bastion\n    HostName bastion.example.com\n    User admin\n"
	os.WriteFile(configPath, []byte(existing), 0600)

	if err := Sync(testHosts, configPath); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(configPath)
	content := string(data)

	if !strings.Contains(content, "Host bastion") {
		t.Fatal("existing content should be preserved")
	}
	if !strings.Contains(content, BeginMarker) {
		t.Fatal("managed block should be appended")
	}
}

func TestSyncReplaceBlock(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")

	// Write initial config with a managed block
	initial := "Host bastion\n    HostName bastion.example.com\n\n" +
		BeginMarker + "\nHost old\n    HostName old.example.com\n\n" + EndMarker + "\n"
	os.WriteFile(configPath, []byte(initial), 0600)

	if err := Sync(testHosts, configPath); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(configPath)
	content := string(data)

	if strings.Contains(content, "Host old") {
		t.Fatal("old host should be replaced")
	}
	if !strings.Contains(content, "Host prod-api") {
		t.Fatal("new hosts should be present")
	}
	if !strings.Contains(content, "Host bastion") {
		t.Fatal("content outside block should be preserved")
	}
}

func TestSyncPreservesOtherContent(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")

	before := "# My SSH config\nHost bastion\n    HostName b.example.com\n\n"
	after := "\n# Footer comment\n"
	initial := before + BeginMarker + "\nHost old\n\n" + EndMarker + after
	os.WriteFile(configPath, []byte(initial), 0600)

	Sync(testHosts, configPath)

	data, _ := os.ReadFile(configPath)
	content := string(data)

	if !strings.Contains(content, "# My SSH config") {
		t.Fatal("header content should be preserved")
	}
	if !strings.Contains(content, "# Footer comment") {
		t.Fatal("footer content should be preserved")
	}
}

func TestBackupCreated(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")

	existing := "Host bastion\n    HostName bastion.example.com\n"
	os.WriteFile(configPath, []byte(existing), 0600)

	Sync(testHosts, configPath)

	backupPath := configPath + ".dlsh-backup"
	data, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal("backup should be created on first write")
	}
	if string(data) != existing {
		t.Fatal("backup should contain original content")
	}

	// Second sync should NOT overwrite backup
	Sync(testHosts, configPath)
	data2, _ := os.ReadFile(backupPath)
	if string(data2) != existing {
		t.Fatal("backup should not be overwritten on subsequent syncs")
	}
}

func TestGenerateBlock(t *testing.T) {
	hosts := []db.Host{
		{Name: "simple", Hostname: "10.0.0.1", Port: 22, Username: "user"},
		{Name: "full", Hostname: "10.0.0.2", Port: 2222, Username: "admin", IdentityKey: "~/.ssh/key", ProxyJump: "bastion"},
	}

	block := GenerateBlock(hosts)

	if !strings.Contains(block, "Host simple") {
		t.Fatal("missing simple host")
	}
	if !strings.Contains(block, "Host full") {
		t.Fatal("missing full host")
	}
	if !strings.Contains(block, "Port 2222") {
		t.Fatal("missing non-default port")
	}
	if !strings.Contains(block, "ProxyJump bastion") {
		t.Fatal("missing proxy jump")
	}
	if !strings.Contains(block, "IdentityFile ~/.ssh/key") {
		t.Fatal("missing identity file")
	}
}
