package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dlgauss/dlsh/internal/tunnel"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(tunnelSuperviseCmd)
}

// tunnelSuperviseCmd is the background process that keeps one forward alive.
// It takes its ssh arguments on stdin, so it never needs the master password.
var tunnelSuperviseCmd = &cobra.Command{
	Use:           tunnel.SuperviseCommand + " <dir>",
	Hidden:        true,
	Args:          cobra.ExactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		var spec tunnel.Spec
		if err := json.NewDecoder(os.Stdin).Decode(&spec); err != nil {
			err = fmt.Errorf("read tunnel spec: %w", err)
			fmt.Fprintln(os.Stdout, err)
			return err
		}

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		return tunnel.ServeProcess(ctx, args[0], spec)
	},
}
