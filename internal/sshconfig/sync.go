// Package sshconfig syncs dlsh hosts into a managed block within ~/.ssh/config.
// Content outside the managed block is never modified.
package sshconfig

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"os"
	"path/filepath"
	"strings"
)

const (
	BeginMarker = "# --- BEGIN dlsh managed block (do not edit) ---"
	EndMarker   = "# --- END dlsh managed block ---"
)

func Sync(hosts []db.Host, configPath string) error {
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("sshconfig sync: %w", err)
	}

	var existing string
	data, err := os.ReadFile(configPath)
	if err == nil {
		existing = string(data)
		// One-time backup
		backupPath := configPath + ".dlsh-backup"
		if _, err := os.Stat(backupPath); os.IsNotExist(err) {
			if err := os.WriteFile(backupPath, data, 0o600); err != nil {
				return fmt.Errorf("sshconfig sync: backup: %w", err)
			}
		}
	}

	block := GenerateBlock(hosts)
	result := replaceBlock(existing, block)

	tmpPath := configPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(result), 0o600); err != nil {
		return fmt.Errorf("sshconfig sync: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("sshconfig sync: %w", err)
	}
	return nil
}

func GenerateBlock(hosts []db.Host) string {
	var b strings.Builder
	b.WriteString(BeginMarker + "\n")
	for _, h := range hosts {
		b.WriteString(fmt.Sprintf("Host %s\n", h.Name))
		b.WriteString(fmt.Sprintf("    HostName %s\n", h.Hostname))
		if h.Port != 22 {
			b.WriteString(fmt.Sprintf("    Port %d\n", h.Port))
		}
		b.WriteString(fmt.Sprintf("    User %s\n", h.Username))
		if h.IdentityKey != "" {
			b.WriteString(fmt.Sprintf("    IdentityFile %s\n", h.IdentityKey))
		}
		if h.ProxyJump != "" {
			b.WriteString(fmt.Sprintf("    ProxyJump %s\n", h.ProxyJump))
		}
		b.WriteString("\n")
	}
	b.WriteString(EndMarker)
	return b.String()
}

func RemoveBlock(configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil // No file, nothing to remove
	}

	content := string(data)
	beginIdx := strings.Index(content, BeginMarker)
	endIdx := strings.Index(content, EndMarker)
	if beginIdx == -1 || endIdx == -1 {
		return nil
	}

	result := content[:beginIdx] + content[endIdx+len(EndMarker):]
	result = strings.TrimRight(result, "\n") + "\n"

	return os.WriteFile(configPath, []byte(result), 0o600)
}

func replaceBlock(existing, block string) string {
	if existing == "" {
		return block + "\n"
	}

	beginIdx := strings.Index(existing, BeginMarker)
	endIdx := strings.Index(existing, EndMarker)

	if beginIdx == -1 || endIdx == -1 {
		// No existing block — append
		result := strings.TrimRight(existing, "\n")
		return result + "\n\n" + block + "\n"
	}

	// Replace existing block
	before := existing[:beginIdx]
	after := existing[endIdx+len(EndMarker):]
	return before + block + after
}
