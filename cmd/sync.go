package cmd

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/sshconfig"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(syncCmd)
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync hosts to ~/.ssh/config",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		hosts, err := store.ListHosts()
		if err != nil {
			return err
		}

		cp, err := sshConfigPath()
		if err != nil {
			return err
		}

		if err := sshconfig.Sync(hosts, cp); err != nil {
			return err
		}

		fmt.Printf("Synced %d hosts to %s\n", len(hosts), cp)
		return nil
	},
}
