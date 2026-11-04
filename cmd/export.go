package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(exportCmd)
}

type ExportForward struct {
	Label       string `json:"label"`
	BindAddress string `json:"bind_address,omitempty"`
	LocalPort   int    `json:"local_port"`
	RemoteHost  string `json:"remote_host"`
	RemotePort  int    `json:"remote_port"`
}

type ExportHost struct {
	Name        string          `json:"name"`
	Hostname    string          `json:"hostname"`
	Port        int             `json:"port"`
	Username    string          `json:"username"`
	IdentityKey string          `json:"identity_key,omitempty"`
	ProxyJump   string          `json:"proxy_jump,omitempty"`
	Tags        string          `json:"tags,omitempty"`
	Notes       string          `json:"notes,omitempty"`
	Forwards    []ExportForward `json:"forwards,omitempty"`
}

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export hosts as JSON to stdout",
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

		var result []ExportHost
		for _, h := range hosts {
			eh := ExportHost{
				Name:        h.Name,
				Hostname:    h.Hostname,
				Port:        h.Port,
				Username:    h.Username,
				IdentityKey: h.IdentityKey,
				ProxyJump:   h.ProxyJump,
				Tags:        h.Tags,
				Notes:       h.Notes,
			}

			fwds, _ := store.ListForwards(h.ID)
			for _, f := range fwds {
				eh.Forwards = append(eh.Forwards, ExportForward{
					Label:       f.Label,
					BindAddress: f.BindAddress,
					LocalPort:   f.LocalPort,
					RemoteHost:  f.RemoteHost,
					RemotePort:  f.RemotePort,
				})
			}

			result = append(result, eh)
		}

		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return fmt.Errorf("encode: %w", err)
		}
		return nil
	},
}
