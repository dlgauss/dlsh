package cmd

import (
	"github.com/dlgauss/dlsh/internal/executor"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(connectCmd)
}

var connectCmd = &cobra.Command{
	Use:     "connect <name>",
	Aliases: []string{"c"},
	Short:   "SSH connect to a host by name",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}

		host, err := store.GetHostByName(args[0])
		if err != nil {
			store.Close()
			return err
		}

		store.UpdateLastConnected(host.ID)
		store.Save()
		store.Close()

		// Replaces current process
		return executor.ExecSSH(*host)
	},
}
