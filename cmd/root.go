// Package cmd implements the cobra CLI commands for dlsh.
package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dlgauss/dlsh/internal/crypto"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var appVersion string

func homeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return home, nil
}

func dlshDir() (string, error) {
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".dlsh"), nil
}

func dbPath() (string, error) {
	dir, err := dlshDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dlsh.db"), nil
}

func saltPath() (string, error) {
	dir, err := dlshDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "salt"), nil
}

func sshConfigPath() (string, error) {
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

func isFirstRun() bool {
	p, err := dbPath()
	if err != nil {
		return true
	}
	_, err = os.Stat(p)
	return os.IsNotExist(err)
}

// openStore prompts for password and opens the encrypted database.
func openStore() (*db.Store, error) {
	if isFirstRun() {
		return nil, fmt.Errorf("no database found — run 'dlsh' first to set up")
	}

	fmt.Fprint(os.Stderr, "Password: ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, fmt.Errorf("read password: %w", err)
	}

	sp, err := saltPath()
	if err != nil {
		return nil, err
	}
	salt, err := crypto.LoadSalt(sp)
	if err != nil {
		return nil, err
	}

	key := crypto.DeriveKey(string(pw), salt)
	dp, err := dbPath()
	if err != nil {
		return nil, err
	}
	store, err := db.Open(dp, key)
	if err != nil {
		return nil, fmt.Errorf("failed to unlock database (wrong password?): %w", err)
	}
	return store, nil
}

var rootCmd = &cobra.Command{
	Use:   "dlsh",
	Short: "SSH connection manager TUI",
	Long:  "A lightweight SSH connection manager with a terminal UI, encrypted storage, and SSH config sync.",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := dlshDir()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot create %s: %w", dir, err)
		}

		dp, err := dbPath()
		if err != nil {
			return err
		}
		sp, err := saltPath()
		if err != nil {
			return err
		}

		firstRun := isFirstRun()
		app := tui.NewApp(dp, sp, firstRun)
		p := tea.NewProgram(app, tea.WithAltScreen())
		_, err = p.Run()
		return err
	},
}

func Execute(version string) {
	appVersion = version
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
