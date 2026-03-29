package tui

import (
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/sshconfig"
	"os"
	"path/filepath"
)

func syncSSHConfig(store *db.Store) {
	hosts, err := store.ListHosts()
	if err != nil {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	configPath := filepath.Join(home, ".ssh", "config")
	sshconfig.Sync(hosts, configPath)
}
