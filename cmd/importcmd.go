package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/sshconfig"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(importCmd)
}

var importCmd = &cobra.Command{
	Use:   "import <file>",
	Short: "Import hosts from JSON file (use - for stdin)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		var r io.Reader
		if args[0] == "-" {
			r = os.Stdin
		} else {
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}

		var hosts []ExportHost
		if err := json.NewDecoder(r).Decode(&hosts); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}

		var created, updated int
		for _, eh := range hosts {
			existing, err := store.GetHostByName(eh.Name)
			if err == nil {
				// Update existing
				existing.Hostname = eh.Hostname
				existing.Port = eh.Port
				existing.Username = eh.Username
				existing.IdentityKey = eh.IdentityKey
				existing.ProxyJump = eh.ProxyJump
				existing.Tags = eh.Tags
				existing.Notes = eh.Notes
				store.UpdateHost(existing)
				updated++
			} else {
				// Create new
				h := &db.Host{
					Name:        eh.Name,
					Hostname:    eh.Hostname,
					Port:        eh.Port,
					Username:    eh.Username,
					IdentityKey: eh.IdentityKey,
					ProxyJump:   eh.ProxyJump,
					Tags:        eh.Tags,
					Notes:       eh.Notes,
				}
				store.CreateHost(h)

				for _, ef := range eh.Forwards {
					store.CreateForward(&db.PortForward{
						HostID:      h.ID,
						Label:       ef.Label,
						BindAddress: ef.BindAddress,
						LocalPort:   ef.LocalPort,
						RemoteHost:  ef.RemoteHost,
						RemotePort:  ef.RemotePort,
					})
				}
				created++
			}
		}

		store.Save()

		if allHosts, err := store.ListHosts(); err == nil {
			if cp, err := sshConfigPath(); err == nil {
				sshconfig.Sync(allHosts, cp)
			}
		}

		fmt.Printf("Imported: %d created, %d updated\n", created, updated)
		return nil
	},
}
