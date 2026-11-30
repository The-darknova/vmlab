package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the vmlab version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if state.jsonOut {
				enc := json.NewEncoder(state.opts.Out)
				enc.SetIndent("", "  ")
				return enc.Encode(struct {
					Version string `json:"version"`
				}{
					Version: state.opts.Version,
				})
			}
			_, err := fmt.Fprintf(state.opts.Out, "vmlab %s\n", state.opts.Version)
			return err
		},
	}
}
