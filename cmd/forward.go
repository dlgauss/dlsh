package cmd

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/executor"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(forwardCmd)
}

var forwardCmd = &cobra.Command{
	Use:   "forward <host> <label>",
	Short: "Start a saved port forward",
	Args:  cobra.ExactArgs(2),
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

		fwds, err := store.ListForwards(host.ID)
		if err != nil {
			return err
		}

		var found bool
		for _, fwd := range fwds {
			if fwd.Label == args[1] {
				found = true
				sshCmd := executor.ForwardCmd(*host, fwd)
				sshCmd.Stdout = os.Stdout
				sshCmd.Stderr = os.Stderr

				if err := sshCmd.Start(); err != nil {
					return err
				}

				fmt.Fprintf(os.Stderr, "Forwarding %s:%d -> %s:%d (Ctrl+C to stop)\n", fwd.BindAddress, fwd.LocalPort, fwd.RemoteHost, fwd.RemotePort)

				sig := make(chan os.Signal, 1)
				signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
				<-sig

				sshCmd.Process.Kill()
				return nil
			}
		}

		if !found {
			return fmt.Errorf("no forward with label '%s' for host '%s'", args[1], args[0])
		}
		return nil
	},
}
