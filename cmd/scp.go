package cmd

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/executor"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(scpCmd)
}

var scpCmd = &cobra.Command{
	Use:   "scp <host> <src> <dst>",
	Short: "SCP file transfer to/from a host",
	Long:  "Transfer files via SCP. Use ':' prefix on the remote path (e.g., :/var/log/app.log for remote, ./local.log for local).",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		host, err := store.GetHostByName(args[0])
		if err != nil {
			return err
		}

		src := args[1]
		dst := args[2]

		// Determine direction: if src starts with ":" it's remote
		if strings.HasPrefix(src, ":") {
			// Download: remote src -> local dst
			return executor.RunSCP(*host, src[1:], dst, true)
		}
		if strings.HasPrefix(dst, ":") {
			// Upload: local src -> remote dst
			return executor.RunSCP(*host, dst[1:], src, false)
		}

		return fmt.Errorf("prefix the remote path with ':' (e.g., :/var/log/app.log)")
	},
}
