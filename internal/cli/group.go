package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"vmlab/internal/libvirt"
	"vmlab/internal/metadata"
)

type groupSummary struct {
	Name    string   `json:"name"`
	Count   int      `json:"count"`
	Running int      `json:"running"`
	Members []string `json:"members"`
}

func newGroupCmd(state *rootState) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "group",
		GroupID: "core",
		Short:   "Manage VM group memberships",
		Long: `Manage vmlab group memberships stored in libvirt domain XML metadata (https://the-darknova.github.io/vmlab/xmlns/v1).

VMs can belong to multiple groups at once, and groups exist implicitly while at
least one VM is assigned to them. Group names must be 1-64 characters starting
with an ASCII letter or digit and containing only letters, digits, '.', '_', or '-'.`,
		Example: `  # Add VMs to a group
  vmlab group add pentest kali ubuntu-target

  # List all groups and member counts
  vmlab group ls

  # Remove a VM from a group
  vmlab group rm pentest ubuntu-target`,
	}

	cmd.AddCommand(
		newGroupAddCmd(state),
		newGroupRmCmd(state),
		newGroupLsCmd(state),
	)

	return cmd
}

func newGroupAddCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "add <group> <vm>...",
		Short: "Assign one or more VMs to a group",
		Long: `Assign one or more libvirt virtual machines to a vmlab group.

All specified VM names are validated against libvirt before any metadata is updated.
VMs that already belong to the group are left unchanged (idempotent), and changes
persist in domain XML metadata for both running and shut-off VMs.

Group names must be 1-64 characters matching ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$.`,
		Example: `  # Add a single VM to a group
  vmlab group add lab debian13

  # Add multiple VMs to a group at once
  vmlab group add pentest kali metasploitable3

  # Output the result as JSON
  vmlab group add lab debian13 --json`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			group := args[0]
			if err := metadata.ValidateGroupName(group); err != nil {
				return err
			}

			client, err := openClient(cmd.Context(), state)
			if err != nil {
				return err
			}
			defer client.Close()

			vmNames := dedupePreserveOrder(args[1:])
			domains, err := lookupAllDomains(cmd.Context(), client, vmNames)
			if err != nil {
				return err
			}

			added := make([]string, 0, len(domains))
			unchanged := make([]string, 0)
			for _, dom := range domains {
				m := metadata.Metadata{Groups: slices.Clone(dom.Groups)}
				if m.HasGroup(group) {
					unchanged = append(unchanged, dom.Name)
					continue
				}
				if err := m.AddGroup(group); err != nil {
					return err
				}
				if err := client.SetDomainGroups(cmd.Context(), dom.Name, m.Groups); err != nil {
					return err
				}
				added = append(added, dom.Name)
			}

			if state.jsonOut {
				return writeJSON(state.opts.Out, struct {
					Group     string   `json:"group"`
					Added     []string `json:"added"`
					Unchanged []string `json:"unchanged"`
				}{
					Group:     group,
					Added:     added,
					Unchanged: unchanged,
				})
			}

			for _, name := range added {
				if _, err := fmt.Fprintf(state.opts.Out, "Added %s to group %q.\n", name, group); err != nil {
					return err
				}
			}
			for _, name := range unchanged {
				if _, err := fmt.Fprintf(state.opts.Out, "%s is already in group %q.\n", name, group); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newGroupRmCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "rm <group> <vm>...",
		Short: "Remove one or more VMs from a group",
		Long: `Remove one or more libvirt virtual machines from a vmlab group.

All specified VM names are validated against libvirt before any metadata is updated.
VMs that do not belong to the group are left unchanged (idempotent). Removing a
VM's last group cleans up the vmlab metadata element from its domain XML.`,
		Example: `  # Remove a single VM from a group
  vmlab group rm lab debian13

  # Remove multiple VMs from a group
  vmlab group rm pentest kali metasploitable3

  # Output the result as JSON
  vmlab group rm lab debian13 --json`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			group := args[0]
			if err := metadata.ValidateGroupName(group); err != nil {
				return err
			}

			client, err := openClient(cmd.Context(), state)
			if err != nil {
				return err
			}
			defer client.Close()

			vmNames := dedupePreserveOrder(args[1:])
			domains, err := lookupAllDomains(cmd.Context(), client, vmNames)
			if err != nil {
				return err
			}

			removed := make([]string, 0, len(domains))
			unchanged := make([]string, 0)
			for _, dom := range domains {
				m := metadata.Metadata{Groups: slices.Clone(dom.Groups)}
				if !m.RemoveGroup(group) {
					unchanged = append(unchanged, dom.Name)
					continue
				}
				if err := client.SetDomainGroups(cmd.Context(), dom.Name, m.Groups); err != nil {
					return err
				}
				removed = append(removed, dom.Name)
			}

			if state.jsonOut {
				return writeJSON(state.opts.Out, struct {
					Group     string   `json:"group"`
					Removed   []string `json:"removed"`
					Unchanged []string `json:"unchanged"`
				}{
					Group:     group,
					Removed:   removed,
					Unchanged: unchanged,
				})
			}

			for _, name := range removed {
				if _, err := fmt.Fprintf(state.opts.Out, "Removed %s from group %q.\n", name, group); err != nil {
					return err
				}
			}
			for _, name := range unchanged {
				if _, err := fmt.Fprintf(state.opts.Out, "%s is not in group %q.\n", name, group); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newGroupLsCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List all vmlab groups and their member VMs",
		Long: `Aggregate all vmlab groups across libvirt domains and display total VM count,
running VM count, and sorted member names.

Pass --json to emit a JSON array of group summary objects.`,
		Example: `  # List all groups in a table
  vmlab group ls

  # Output groups as JSON
  vmlab group ls --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := openClient(cmd.Context(), state)
			if err != nil {
				return err
			}
			defer client.Close()

			domains, err := client.ListDomains(cmd.Context())
			if err != nil {
				return err
			}

			summaries := summarizeGroups(domains)
			if state.jsonOut {
				return writeJSON(state.opts.Out, summaries)
			}

			if len(summaries) == 0 {
				_, err := fmt.Fprintln(state.opts.Out, "No groups found.")
				return err
			}

			tw := tabwriter.NewWriter(state.opts.Out, 0, 4, 2, ' ', 0)
			if _, err := fmt.Fprintln(tw, "GROUP\tVMS\tRUNNING\tMEMBERS"); err != nil {
				return err
			}
			for _, s := range summaries {
				if _, err := fmt.Fprintf(tw, "%s\t%d\t%d\t%s\n",
					s.Name,
					s.Count,
					s.Running,
					strings.Join(s.Members, ","),
				); err != nil {
					return err
				}
			}
			return tw.Flush()
		},
	}
}

func openClient(ctx context.Context, state *rootState) (libvirt.Client, error) {
	if state.opts.ClientFactory == nil {
		return nil, errors.New("libvirt client factory is not configured")
	}
	return state.opts.ClientFactory(ctx, state.resolvedURI())
}

func dedupePreserveOrder(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func lookupAllDomains(ctx context.Context, client libvirt.Client, names []string) ([]libvirt.Domain, error) {
	domains := make([]libvirt.Domain, 0, len(names))
	for _, name := range names {
		dom, err := client.GetDomain(ctx, name)
		if err != nil {
			return nil, err
		}
		domains = append(domains, dom)
	}
	return domains, nil
}

func summarizeGroups(domains []libvirt.Domain) []groupSummary {
	byGroup := make(map[string]*groupSummary)
	for _, dom := range domains {
		for _, g := range dom.Groups {
			s, ok := byGroup[g]
			if !ok {
				s = &groupSummary{
					Name:    g,
					Members: make([]string, 0),
				}
				byGroup[g] = s
			}
			s.Count++
			if dom.State == libvirt.StateRunning {
				s.Running++
			}
			s.Members = append(s.Members, dom.Name)
		}
	}

	out := make([]groupSummary, 0, len(byGroup))
	for _, s := range byGroup {
		sort.Strings(s.Members)
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
