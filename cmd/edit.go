package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"

	"github.com/dlgauss/dlsh/internal/sshconfig"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(editCmd)
}

var editCmd = &cobra.Command{
	Use:     "edit <name>",
	Aliases: []string{"e"},
	Short:   "Edit an existing host interactively",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		host, err := store.GetHostByName(args[0])
		if err != nil {
			return fmt.Errorf("host '%s' not found", args[0])
		}

		reader := bufio.NewReader(os.Stdin)

		name := promptDefault(reader, "Name", host.Name)
		hostname := promptDefault(reader, "Hostname", host.Hostname)

		portStr := promptDefault(reader, "Port", strconv.Itoa(host.Port))
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("invalid port")
		}

		username := promptDefault(reader, "Username", host.Username)
		identityKey := promptDefault(reader, "Identity key", host.IdentityKey)
		proxyJump := promptDefault(reader, "Proxy jump", host.ProxyJump)
		tags := promptDefault(reader, "Tags", host.Tags)
		notes := promptDefault(reader, "Notes", host.Notes)

		host.Name = name
		host.Hostname = hostname
		host.Port = port
		host.Username = username
		host.IdentityKey = identityKey
		host.ProxyJump = proxyJump
		host.Tags = tags
		host.Notes = notes

		if err := store.UpdateHost(host); err != nil {
			return err
		}

		store.Save()

		if hosts, err := store.ListHosts(); err == nil {
			if cp, err := sshConfigPath(); err == nil {
				sshconfig.Sync(hosts, cp)
			}
		}

		fmt.Printf("Host '%s' updated.\n", host.Name)
		return nil
	},
}

func promptDefault(reader *bufio.Reader, label, current string) string {
	var input string
	if current != "" {
		input = prompt(reader, fmt.Sprintf("%s [%s]: ", label, current))
	} else {
		input = prompt(reader, label+": ")
	}
	if input == "" {
		return current
	}
	return input
}
