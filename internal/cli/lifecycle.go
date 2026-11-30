package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"vmlab/internal/libvirt"
	"vmlab/internal/metadata"
)

const (
	lifecycleConcurrency = 8
	defaultStopTimeout   = 60 * time.Second
)

// ErrGroupNotFound indicates that no libvirt domains belong to the requested group.
var ErrGroupNotFound = errors.New("group not found")

type lifecycleResult struct {
	VM      string        `json:"vm"`
	Action  string        `json:"action"`
	Status  string        `json:"status"`
	State   libvirt.State `json:"state"`
	Message string        `json:"message,omitempty"`
}

type lifecycleReport struct {
	Group   string            `json:"group"`
	Action  string            `json:"action"`
	Results []lifecycleResult `json:"results"`
}

type groupStatusReport struct {
	Group   string           `json:"group"`
	Total   int              `json:"total"`
	Running int              `json:"running"`
	ShutOff int              `json:"shut_off"`
	Other   int              `json:"other"`
	VMs     []libvirt.Domain `json:"vms"`
}

func newStartCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:     "start <group>",
		GroupID: "core",
		Short:   "Start all VMs in a group",
		Long: `Boot all shut-off virtual machines belonging to a vmlab group concurrently.

VMs that are already running are skipped cleanly (idempotent). Individual VM
failures are reported in the output without aborting sibling VMs, and the
command exits non-zero if any VM failed to start.`,
		Example: `  # Start all VMs in group lab
  vmlab start lab

  # Emit structured JSON output
  vmlab start lab --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			group := args[0]
			ctx := cmd.Context()

			client, domains, err := openGroupDomains(ctx, state, group)
			if err != nil {
				return err
			}
			defer client.Close()

			const action = "start"
			results := runGroupLifecycle(ctx, domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				if dom.State == libvirt.StateRunning {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "skipped",
						State:   dom.State,
						Message: "already running",
					}
				}
				if err := client.StartDomain(ctx, dom.Name); err != nil {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "error",
						State:   dom.State,
						Message: err.Error(),
					}
				}
				return lifecycleResult{
					VM:     dom.Name,
					Action: action,
					Status: "ok",
					State:  refreshDomainState(ctx, client, dom.Name, libvirt.StateRunning),
				}
			})

			return renderLifecycleReport(state, group, action, results)
		},
	}
}

func newStopCmd(state *rootState) *cobra.Command {
	var (
		force   bool
		wait    bool
		timeout time.Duration
	)

	cmd := &cobra.Command{
		Use:     "stop <group>",
		GroupID: "core",
		Short:   "Stop all VMs in a group",
		Long: `Shut down all active virtual machines belonging to a vmlab group concurrently.

By default, stop sends an ACPI/guest-agent shutdown signal and returns without
waiting. Pass --wait to poll until every VM reaches the "shut off" state (bounded
by --timeout), or pass --force to immediately power off VMs via DomainDestroy.
VMs that are already shut off are skipped cleanly (idempotent).`,
		Example: `  # Send graceful shutdown to all VMs in group lab
  vmlab stop lab

  # Wait up to 90s for all VMs to shut off cleanly
  vmlab stop lab --wait --timeout 90s

  # Force power off all active VMs in group lab
  vmlab stop lab --force

  # Emit structured JSON output
  vmlab stop lab --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return errors.New("--timeout must be greater than 0")
			}

			group := args[0]
			ctx := cmd.Context()

			client, domains, err := openGroupDomains(ctx, state, group)
			if err != nil {
				return err
			}
			defer client.Close()

			action := "stop"
			if force {
				action = "force-stop"
			}

			pollInterval := state.pollInterval()
			results := runGroupLifecycle(ctx, domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				if dom.State == libvirt.StateShutOff {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "skipped",
						State:   dom.State,
						Message: "already shut off",
					}
				}

				if force {
					if err := client.DestroyDomain(ctx, dom.Name); err != nil {
						return lifecycleResult{
							VM:      dom.Name,
							Action:  action,
							Status:  "error",
							State:   dom.State,
							Message: err.Error(),
						}
					}
					return lifecycleResult{
						VM:     dom.Name,
						Action: action,
						Status: "ok",
						State:  refreshDomainState(ctx, client, dom.Name, libvirt.StateShutOff),
					}
				}

				if err := client.ShutdownDomain(ctx, dom.Name); err != nil {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "error",
						State:   dom.State,
						Message: err.Error(),
					}
				}

				if wait {
					finalState, err := waitForShutOff(ctx, client, dom.Name, timeout, pollInterval)
					if err != nil {
						return lifecycleResult{
							VM:      dom.Name,
							Action:  action,
							Status:  "error",
							State:   finalState,
							Message: err.Error(),
						}
					}
					return lifecycleResult{
						VM:     dom.Name,
						Action: action,
						Status: "ok",
						State:  finalState,
					}
				}

				return lifecycleResult{
					VM:      dom.Name,
					Action:  action,
					Status:  "ok",
					State:   refreshDomainState(ctx, client, dom.Name, dom.State),
					Message: "shutdown signal sent",
				}
			})

			return renderLifecycleReport(state, group, action, results)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "force immediate power off instead of graceful shutdown")
	cmd.Flags().BoolVarP(&wait, "wait", "w", false, "wait until VMs reach the shut off state")
	cmd.Flags().DurationVar(&timeout, "timeout", defaultStopTimeout, "maximum duration to wait for shutdown when --wait is set")
	return cmd
}

func newRestartCmd(state *rootState) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "restart <group>",
		GroupID: "core",
		Short:   "Restart all running VMs in a group",
		Long: `Restart all active virtual machines belonging to a vmlab group concurrently.

By default, restart requests a graceful guest reboot. Pass --force to perform
an immediate hardware reset without guest shutdown. Shut-off VMs are skipped
cleanly (idempotent).`,
		Example: `  # Gracefully reboot all running VMs in group lab
  vmlab restart lab

  # Force hard reset for all running VMs in group lab
  vmlab restart lab --force

  # Emit structured JSON output
  vmlab restart lab --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			group := args[0]
			ctx := cmd.Context()

			client, domains, err := openGroupDomains(ctx, state, group)
			if err != nil {
				return err
			}
			defer client.Close()

			action := "restart"
			if force {
				action = "force-restart"
			}

			results := runGroupLifecycle(ctx, domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				if dom.State == libvirt.StateShutOff {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "skipped",
						State:   dom.State,
						Message: "not running",
					}
				}

				var err error
				if force {
					err = client.ResetDomain(ctx, dom.Name)
				} else {
					err = client.RebootDomain(ctx, dom.Name)
				}
				if err != nil {
					return lifecycleResult{
						VM:      dom.Name,
						Action:  action,
						Status:  "error",
						State:   dom.State,
						Message: err.Error(),
					}
				}

				return lifecycleResult{
					VM:     dom.Name,
					Action: action,
					Status: "ok",
					State:  refreshDomainState(ctx, client, dom.Name, dom.State),
				}
			})

			return renderLifecycleReport(state, group, action, results)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "force immediate hardware reset instead of graceful reboot")
	return cmd
}

func newStatusCmd(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:     "status <group>",
		GroupID: "core",
		Short:   "Show status summary and member states for a group",
		Long: `Inspect all virtual machines belonging to a vmlab group and display an
aggregate state summary alongside per-VM state, vCPU count, memory allocation,
and group memberships. Pass --json for structured status output.`,
		Example: `  # Show status for group lab
  vmlab status lab

  # Emit structured JSON output
  vmlab status lab --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			group := args[0]
			ctx := cmd.Context()

			client, domains, err := openGroupDomains(ctx, state, group)
			if err != nil {
				return err
			}
			defer client.Close()

			report := buildGroupStatusReport(group, domains)
			if state.jsonOut {
				return writeJSON(state.opts.Out, report)
			}

			summary := fmt.Sprintf("Group: %s (%d total: %d running, %d shut off", report.Group, report.Total, report.Running, report.ShutOff)
			if report.Other > 0 {
				summary += fmt.Sprintf(", %d other", report.Other)
			}
			summary += ")"
			if _, err := fmt.Fprintln(state.opts.Out, summary); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(state.opts.Out); err != nil {
				return err
			}

			tw := tabwriter.NewWriter(state.opts.Out, 0, 4, 2, ' ', 0)
			if _, err := fmt.Fprintln(tw, "NAME\tSTATE\tVCPU\tMEMORY\tGROUPS"); err != nil {
				return err
			}
			for _, d := range report.VMs {
				if _, err := fmt.Fprintf(tw, "%s\t%s\t%d\t%d MiB\t%s\n",
					d.Name,
					d.State,
					d.VCPUs,
					domainMemoryMiB(d),
					strings.Join(d.Groups, ","),
				); err != nil {
					return err
				}
			}
			return tw.Flush()
		},
	}
}

func openGroupDomains(ctx context.Context, state *rootState, group string) (libvirt.Client, []libvirt.Domain, error) {
	if err := metadata.ValidateGroupName(group); err != nil {
		return nil, nil, err
	}

	client, err := openClient(ctx, state)
	if err != nil {
		return nil, nil, err
	}

	domains, err := domainsInGroup(ctx, client, group)
	if err != nil {
		_ = client.Close()
		return nil, nil, err
	}

	return client, domains, nil
}

func domainsInGroup(ctx context.Context, client libvirt.Client, group string) ([]libvirt.Domain, error) {
	if err := metadata.ValidateGroupName(group); err != nil {
		return nil, err
	}

	allDomains, err := client.ListDomains(ctx)
	if err != nil {
		return nil, err
	}

	matched := make([]libvirt.Domain, 0)
	for _, d := range allDomains {
		if !slices.Contains(d.Groups, group) {
			continue
		}
		if d.Groups == nil {
			d.Groups = []string{}
		}
		matched = append(matched, d)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Name < matched[j].Name
	})

	if len(matched) == 0 {
		return nil, fmt.Errorf("%w: %s (no VMs assigned)", ErrGroupNotFound, group)
	}

	return matched, nil
}

func runGroupLifecycle(
	ctx context.Context,
	domains []libvirt.Domain,
	fn func(context.Context, libvirt.Domain) lifecycleResult,
) []lifecycleResult {
	return runConcurrent(ctx, domains, fn)
}

func runConcurrent[T, R any](
	ctx context.Context,
	items []T,
	fn func(context.Context, T) R,
) []R {
	results := make([]R, len(items))
	sem := make(chan struct{}, lifecycleConcurrency)
	var wg sync.WaitGroup

	for i, item := range items {
		wg.Add(1)
		go func(idx int, v T) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = fn(ctx, v)
		}(i, item)
	}

	wg.Wait()
	return results
}

func refreshDomainState(ctx context.Context, client libvirt.Client, name string, fallback libvirt.State) libvirt.State {
	dom, err := client.GetDomain(ctx, name)
	if err != nil {
		return fallback
	}
	return dom.State
}

func waitForShutOff(
	ctx context.Context,
	client libvirt.Client,
	name string,
	timeout, pollInterval time.Duration,
) (libvirt.State, error) {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	lastState := libvirt.StateShutdown
	for {
		dom, err := client.GetDomain(waitCtx, name)
		if err == nil {
			lastState = dom.State
			if dom.State == libvirt.StateShutOff {
				return libvirt.StateShutOff, nil
			}
		} else if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return lastState, fmt.Errorf("timed out waiting for %q to shut off after %s (last state: %s)", name, timeout, lastState)
		}

		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return lastState, ctx.Err()
			}
			return lastState, fmt.Errorf("timed out waiting for %q to shut off after %s (last state: %s)", name, timeout, lastState)
		case <-ticker.C:
		}
	}
}

func buildGroupStatusReport(group string, domains []libvirt.Domain) groupStatusReport {
	report := groupStatusReport{
		Group: group,
		Total: len(domains),
		VMs:   domains,
	}
	for _, d := range domains {
		switch d.State {
		case libvirt.StateRunning:
			report.Running++
		case libvirt.StateShutOff:
			report.ShutOff++
		default:
			report.Other++
		}
	}
	return report
}

func renderLifecycleReport(state *rootState, group, action string, results []lifecycleResult) error {
	if state.jsonOut {
		if err := writeJSON(state.opts.Out, lifecycleReport{
			Group:   group,
			Action:  action,
			Results: results,
		}); err != nil {
			return err
		}
	} else {
		tw := tabwriter.NewWriter(state.opts.Out, 0, 4, 2, ' ', 0)
		if _, err := fmt.Fprintln(tw, "VM\tACTION\tSTATUS\tSTATE\tMESSAGE"); err != nil {
			return err
		}
		for _, r := range results {
			msg := r.Message
			if msg == "" {
				msg = "-"
			}
			if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
				r.VM,
				r.Action,
				r.Status,
				r.State,
				msg,
			); err != nil {
				return err
			}
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	failed := 0
	for _, r := range results {
		if r.Status == "error" {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d VMs failed during %s", failed, len(results), action)
	}
	return nil
}

func domainMemoryMiB(d libvirt.Domain) uint64 {
	memMiB := d.MemoryKiB / 1024
	if memMiB == 0 {
		memMiB = d.MaxMemoryKiB / 1024
	}
	return memMiB
}
