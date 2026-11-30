package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"vmlab/internal/libvirt"
)

func newLsCmd(state *rootState) *cobra.Command {
	var (
		groupFilter string
		ungrouped   bool
	)

	cmd := &cobra.Command{
		Use:     "ls",
		GroupID: "core",
		Short:   "List virtual machines and their vmlab groups",
		Long: `List all libvirt domains with their power state, assigned vmlab groups, vCPU count, and memory allocation.

Filter output to a specific group with --group, or show only VMs with no assigned
groups with --ungrouped. The --group and --ungrouped flags are mutually exclusive.
Pass --json to emit a JSON array of domain records.`,
		Example: `  # List all VMs
  vmlab ls

  # List VMs belonging to a specific group
  vmlab ls --group lab

  # List VMs not assigned to any group
  vmlab ls --ungrouped

  # Output JSON for scripting
  vmlab ls --json

  # Target a user session libvirt daemon
  vmlab --uri qemu:///session ls`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if groupFilter != "" && ungrouped {
				return errors.New("--group and --ungrouped cannot be used together")
			}
			if state.opts.ClientFactory == nil {
				return errors.New("libvirt client factory is not configured")
			}

			ctx := cmd.Context()
			client, err := state.opts.ClientFactory(ctx, state.resolvedURI())
			if err != nil {
				return err
			}
			defer client.Close()

			domains, err := client.ListDomains(ctx)
			if err != nil {
				return err
			}

			filtered := make([]libvirt.Domain, 0, len(domains))
			for _, d := range domains {
				if groupFilter != "" && !slices.Contains(d.Groups, groupFilter) {
					continue
				}
				if ungrouped && len(d.Groups) > 0 {
					continue
				}
				if d.Groups == nil {
					d.Groups = []string{}
				}
				filtered = append(filtered, d)
			}

			if state.jsonOut {
				enc := json.NewEncoder(state.opts.Out)
				enc.SetIndent("", "  ")
				return enc.Encode(filtered)
			}

			if len(filtered) == 0 {
				if groupFilter != "" {
					_, err := fmt.Fprintf(state.opts.Out, "No VMs found in group %q.\n", groupFilter)
					return err
				}
				if ungrouped {
					_, err := fmt.Fprintln(state.opts.Out, "No ungrouped VMs found.")
					return err
				}
				_, err := fmt.Fprintln(state.opts.Out, "No VMs found.")
				return err
			}

			tw := tabwriter.NewWriter(state.opts.Out, 0, 4, 2, ' ', 0)
			if _, err := fmt.Fprintln(tw, "NAME\tSTATE\tGROUPS\tVCPU\tMEMORY"); err != nil {
				return err
			}
			for _, d := range filtered {
				groupsStr := "-"
				if len(d.Groups) > 0 {
					groupsStr = strings.Join(d.Groups, ",")
				}
				memMiB := d.MemoryKiB / 1024
				if memMiB == 0 {
					memMiB = d.MaxMemoryKiB / 1024
				}
				if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d MiB\n",
					d.Name,
					d.State,
					groupsStr,
					d.VCPUs,
					memMiB,
				); err != nil {
					return err
				}
			}
			return tw.Flush()
		},
	}

	cmd.Flags().StringVarP(&groupFilter, "group", "g", "", "filter VMs by group name")
	cmd.Flags().BoolVar(&ungrouped, "ungrouped", false, "only show VMs not assigned to any group")
	return cmd
}
