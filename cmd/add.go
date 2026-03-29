package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/sshconfig"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(addCmd)
}

var addCmd = &cobra.Command{
	Use:     "add",
	Aliases: []string{"a"},
	Short:   "Add a new host interactively",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		reader := bufio.NewReader(os.Stdin)

		name := prompt(reader, "Name (no spaces): ")
		if name == "" {
			return fmt.Errorf("name is required")
		}

		hostname := prompt(reader, "Hostname: ")
		if hostname == "" {
			return fmt.Errorf("hostname is required")
		}

		portStr := prompt(reader, "Port [22]: ")
		port := 22
		if portStr != "" {
			p, err := strconv.Atoi(portStr)
			if err != nil || p < 1 || p > 65535 {
				return fmt.Errorf("invalid port")
			}
			port = p
		}

		username := prompt(reader, "Username: ")
		if username == "" {
			return fmt.Errorf("username is required")
		}

		identityKey := prompt(reader, "Identity key (optional): ")
		proxyJump := prompt(reader, "Proxy jump (optional): ")
		tags := prompt(reader, "Tags (comma-separated, optional): ")
		notes := prompt(reader, "Notes (optional): ")

		h := &db.Host{
			Name:        name,
			Hostname:    hostname,
			Port:        port,
			Username:    username,
			IdentityKey: identityKey,
			ProxyJump:   proxyJump,
			Tags:        tags,
			Notes:       notes,
		}

		if err := store.CreateHost(h); err != nil {
			return err
		}

		store.Save()

		if hosts, err := store.ListHosts(); err == nil {
			if cp, err := sshConfigPath(); err == nil {
				sshconfig.Sync(hosts, cp)
			}
		}

		fmt.Printf("Host '%s' added.\n", name)
		return nil
	},
}

func prompt(reader *bufio.Reader, label string) string {
	if label != "" {
		fmt.Fprint(os.Stderr, label)
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return ""
	}
	return strings.TrimSpace(line)
}
