package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/dlgauss/dlsh/internal/db"

	"github.com/spf13/cobra"
)

func init() {
	listCmd.Flags().StringVar(&listTag, "tag", "", "filter by tag (use + for AND, e.g. prod+api)")
	rootCmd.AddCommand(listCmd)
}

var listTag string

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"l"},
	Short:   "List all hosts",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()

		var hosts []db.Host

		if listTag != "" {
			hosts, err = store.ListHostsByTag(listTag)
		} else {
			hosts, err = store.ListHosts()
		}
		if err != nil {
			return err
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "SHORT\tNAME\tHOSTNAME\tPORT\tUSER\tTAGS")
		for _, h := range hosts {
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\n", h.ShortName, h.Name, h.Hostname, h.Port, h.Username, h.Tags)
		}
		return w.Flush()
	},
}
