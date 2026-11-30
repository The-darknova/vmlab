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

var (
	// ErrGroupNotFound indicates that no libvirt domains belong to the requested group.
	ErrGroupNotFound = errors.New("group not found")

	// ErrTargetNotFound indicates that no matching group or VM was found.
	ErrTargetNotFound = errors.New("target not found")

	// ErrAmbiguousTarget indicates that a target name matches both a group and a VM.
	ErrAmbiguousTarget = errors.New("ambiguous target")
)

type targetSelection struct {
	Name    string
	Kind    string // "group", "vm", "ungrouped", or "all"
	Domains []libvirt.Domain
}

type lifecycleResult struct {
	VM      string        `json:"vm"`
	Action  string        `json:"action"`
	Status  string        `json:"status"`
	State   libvirt.State `json:"state"`
	Message string        `json:"message,omitempty"`
}

type lifecycleReport struct {
	Target     string            `json:"target"`
	TargetType string            `json:"target_type"`
	Group      string            `json:"group,omitempty"`
	Action     string            `json:"action"`
	Results    []lifecycleResult `json:"results"`
}

type groupStatusReport struct {
	Target     string           `json:"target"`
	TargetType string           `json:"target_type"`
	Group      string           `json:"group,omitempty"`
	Total      int              `json:"total"`
	Running    int              `json:"running"`
	ShutOff    int              `json:"shut_off"`
	Other      int              `json:"other"`
	VMs        []libvirt.Domain `json:"vms"`
}

func newStartCmd(state *rootState) *cobra.Command {
	var (
		groupFlag string
		vmFlag    string
		ungrouped bool
	)

	cmd := &cobra.Command{
		Use:     "start [target]",
		GroupID: "core",
		Short:   "Start VMs in a group or a single VM",
		Long: `Boot shut-off virtual machines or resume paused VMs concurrently for a vmlab
group, a single VM (including ungrouped VMs), or all ungrouped VMs.

VMs that are already running are skipped cleanly (idempotent), and paused VMs
are resumed. Individual VM failures are reported without aborting sibling VMs,
and the command exits non-zero if any VM failed to start.`,
		Example: `  # Start a group or an individual VM (auto-detected)
  vmlab start lab
  vmlab start debian13

  # Explicitly target a group, VM, or all ungrouped VMs
  vmlab start --group lab
  vmlab start --vm debian13
  vmlab start --ungrouped

  # Emit structured JSON output
  vmlab start lab --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sel, err := openTargetSelection(ctx, state, args, groupFlag, vmFlag, ungrouped, false)
			if err != nil {
				return err
			}
			defer client.Close()

			const action = "start"
			results := runGroupLifecycle(ctx, sel.Domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				return startOneDomain(ctx, client, dom, action)
			})

			return renderLifecycleReport(state, sel, action, results)
		},
	}

	addTargetFlags(cmd, &groupFlag, &vmFlag, &ungrouped)
	return cmd
}

func startOneDomain(ctx context.Context, client libvirt.Client, dom libvirt.Domain, action string) lifecycleResult {
	switch dom.State {
	case libvirt.StateRunning:
		return lifecycleResult{
			VM:      dom.Name,
			Action:  action,
			Status:  "skipped",
			State:   dom.State,
			Message: "already running",
		}
	case libvirt.StatePaused:
		if err := client.ResumeDomain(ctx, dom.Name); err != nil {
			return lifecycleResult{
				VM:      dom.Name,
				Action:  action,
				Status:  "error",
				State:   dom.State,
				Message: err.Error(),
			}
		}
		return lifecycleResult{
			VM:      dom.Name,
			Action:  action,
			Status:  "ok",
			State:   refreshDomainState(ctx, client, dom.Name, libvirt.StateRunning),
			Message: "resumed from paused",
		}
	default:
		if err := client.StartDomain(ctx, dom.Name); err != nil {
			if errors.Is(err, libvirt.ErrDomainAlreadyRunning) {
				return lifecycleResult{
					VM:      dom.Name,
					Action:  action,
					Status:  "skipped",
					State:   libvirt.StateRunning,
					Message: "already running",
				}
			}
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
	}
}

func newStopCmd(state *rootState) *cobra.Command {
	var (
		groupFlag string
		vmFlag    string
		ungrouped bool
		force     bool
		wait      bool
		timeout   time.Duration
	)

	cmd := &cobra.Command{
		Use:     "stop [target]",
		GroupID: "core",
		Short:   "Stop VMs in a group or a single VM",
		Long: `Shut down active virtual machines concurrently for a vmlab group, a single VM
(including ungrouped VMs), or all ungrouped VMs.

By default, stop sends an ACPI/guest-agent shutdown signal and returns without
waiting. Pass --wait to poll until every VM reaches the "shut off" state (bounded
by --timeout), or pass --force to immediately power off VMs via DomainDestroy.
VMs that are already shut off (or stop concurrently mid-flight) are skipped
cleanly (idempotent).`,
		Example: `  # Stop a group or an individual VM (auto-detected)
  vmlab stop lab
  vmlab stop debian13

  # Wait up to 90s for all VMs in a group or ungrouped VMs to shut off
  vmlab stop lab --wait --timeout 90s
  vmlab stop --ungrouped --wait

  # Force power off immediately
  vmlab stop lab --force

  # Emit structured JSON output
  vmlab stop lab --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return errors.New("--timeout must be greater than 0")
			}

			ctx := cmd.Context()
			client, sel, err := openTargetSelection(ctx, state, args, groupFlag, vmFlag, ungrouped, false)
			if err != nil {
				return err
			}
			defer client.Close()

			action := "stop"
			if force {
				action = "force-stop"
			}

			pollInterval := state.pollInterval()
			results := runGroupLifecycle(ctx, sel.Domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				return stopOneDomain(ctx, client, dom, action, force, wait, timeout, pollInterval)
			})

			return renderLifecycleReport(state, sel, action, results)
		},
	}

	addTargetFlags(cmd, &groupFlag, &vmFlag, &ungrouped)
	cmd.Flags().BoolVarP(&force, "force", "f", false, "force immediate power off instead of graceful shutdown")
	cmd.Flags().BoolVarP(&wait, "wait", "w", false, "wait until VMs reach the shut off state")
	cmd.Flags().DurationVar(&timeout, "timeout", defaultStopTimeout, "maximum duration to wait for shutdown when --wait is set")
	return cmd
}

func stopOneDomain(
	ctx context.Context,
	client libvirt.Client,
	dom libvirt.Domain,
	action string,
	force, wait bool,
	timeout, pollInterval time.Duration,
) lifecycleResult {
	switch dom.State {
	case libvirt.StateShutOff:
		return lifecycleResult{
			VM:      dom.Name,
			Action:  action,
			Status:  "skipped",
			State:   dom.State,
			Message: "already shut off",
		}
	case libvirt.StateShutdown:
		if force {
			return destroyDomainResult(ctx, client, dom, action)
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
			Status:  "skipped",
			State:   dom.State,
			Message: "already shutting down",
		}
	case libvirt.StatePaused:
		if force {
			return destroyDomainResult(ctx, client, dom, action)
		}
		return lifecycleResult{
			VM:      dom.Name,
			Action:  action,
			Status:  "error",
			State:   dom.State,
			Message: "VM is paused; use --force to power off",
		}
	default:
		if force {
			return destroyDomainResult(ctx, client, dom, action)
		}

		if err := client.ShutdownDomain(ctx, dom.Name); err != nil {
			if errors.Is(err, libvirt.ErrDomainNotRunning) {
				return lifecycleResult{
					VM:      dom.Name,
					Action:  action,
					Status:  "skipped",
					State:   libvirt.StateShutOff,
					Message: "already shut off",
				}
			}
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
	}
}

func destroyDomainResult(ctx context.Context, client libvirt.Client, dom libvirt.Domain, action string) lifecycleResult {
	if err := client.DestroyDomain(ctx, dom.Name); err != nil {
		if errors.Is(err, libvirt.ErrDomainNotRunning) {
			return lifecycleResult{
				VM:      dom.Name,
				Action:  action,
				Status:  "skipped",
				State:   libvirt.StateShutOff,
				Message: "already shut off",
			}
		}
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

func newRestartCmd(state *rootState) *cobra.Command {
	var (
		groupFlag string
		vmFlag    string
		ungrouped bool
		force     bool
	)

	cmd := &cobra.Command{
		Use:     "restart [target]",
		GroupID: "core",
		Short:   "Restart running VMs in a group or a single VM",
		Long: `Restart active virtual machines concurrently for a vmlab group, a single VM
(including ungrouped VMs), or all ungrouped VMs.

By default, restart requests a graceful guest reboot. Pass --force to perform
an immediate hardware reset without guest shutdown. Shut-off VMs are skipped
cleanly (idempotent).`,
		Example: `  # Gracefully reboot a group or a single VM
  vmlab restart lab
  vmlab restart debian13

  # Restart all running ungrouped VMs
  vmlab restart --ungrouped

  # Force hard reset
  vmlab restart lab --force

  # Emit structured JSON output
  vmlab restart lab --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sel, err := openTargetSelection(ctx, state, args, groupFlag, vmFlag, ungrouped, false)
			if err != nil {
				return err
			}
			defer client.Close()

			action := "restart"
			if force {
				action = "force-restart"
			}

			results := runGroupLifecycle(ctx, sel.Domains, func(ctx context.Context, dom libvirt.Domain) lifecycleResult {
				return restartOneDomain(ctx, client, dom, action, force)
			})

			return renderLifecycleReport(state, sel, action, results)
		},
	}

	addTargetFlags(cmd, &groupFlag, &vmFlag, &ungrouped)
	cmd.Flags().BoolVarP(&force, "force", "f", false, "force immediate hardware reset instead of graceful reboot")
	return cmd
}

func restartOneDomain(ctx context.Context, client libvirt.Client, dom libvirt.Domain, action string, force bool) lifecycleResult {
	switch dom.State {
	case libvirt.StateShutOff, libvirt.StateCrashed:
		return lifecycleResult{
			VM:      dom.Name,
			Action:  action,
			Status:  "skipped",
			State:   dom.State,
			Message: "not running",
		}
	case libvirt.StatePaused:
		if !force {
			return lifecycleResult{
				VM:      dom.Name,
				Action:  action,
				Status:  "error",
				State:   dom.State,
				Message: "VM is paused; resume with vmlab start or use --force",
			}
		}
	}

	var err error
	if force {
		err = client.ResetDomain(ctx, dom.Name)
	} else {
		err = client.RebootDomain(ctx, dom.Name)
	}
	if err != nil {
		if errors.Is(err, libvirt.ErrDomainNotRunning) {
			return lifecycleResult{
				VM:      dom.Name,
				Action:  action,
				Status:  "skipped",
				State:   libvirt.StateShutOff,
				Message: "not running",
			}
		}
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
}

func newStatusCmd(state *rootState) *cobra.Command {
	var (
		groupFlag string
		vmFlag    string
		ungrouped bool
	)

	cmd := &cobra.Command{
		Use:     "status [target]",
		GroupID: "core",
		Short:   "Show status summary and states for a group or VM",
		Long: `Inspect virtual machines belonging to a vmlab group, a single VM (including
ungrouped VMs), or all ungrouped VMs and display an aggregate state summary
alongside per-VM state, vCPU count, memory allocation, and group memberships.
Pass --json for structured status output.`,
		Example: `  # Show status for a group or single VM
  vmlab status lab
  vmlab status debian13

  # Show status for all ungrouped VMs
  vmlab status --ungrouped

  # Emit structured JSON output
  vmlab status lab --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, sel, err := openTargetSelection(ctx, state, args, groupFlag, vmFlag, ungrouped, false)
			if err != nil {
				return err
			}
			defer client.Close()

			report := buildGroupStatusReport(sel)
			if state.jsonOut {
				return writeJSON(state.opts.Out, report)
			}

			summary := formatStatusSummary(report)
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
				groupsStr := "-"
				if len(d.Groups) > 0 {
					groupsStr = strings.Join(d.Groups, ",")
				}
				if _, err := fmt.Fprintf(tw, "%s\t%s\t%d\t%d MiB\t%s\n",
					d.Name,
					d.State,
					d.VCPUs,
					domainMemoryMiB(d),
					groupsStr,
				); err != nil {
					return err
				}
			}
			return tw.Flush()
		},
	}

	addTargetFlags(cmd, &groupFlag, &vmFlag, &ungrouped)
	return cmd
}

func formatStatusSummary(report groupStatusReport) string {
	switch report.TargetType {
	case "vm":
		if len(report.VMs) == 1 {
			return fmt.Sprintf("VM: %s (%s)", report.Target, report.VMs[0].State)
		}
		return fmt.Sprintf("VM: %s", report.Target)
	case "ungrouped":
		summary := fmt.Sprintf("Ungrouped VMs (%d total: %d running, %d shut off", report.Total, report.Running, report.ShutOff)
		if report.Other > 0 {
			summary += fmt.Sprintf(", %d other", report.Other)
		}
		return summary + ")"
	default:
		summary := fmt.Sprintf("Group: %s (%d total: %d running, %d shut off", report.Target, report.Total, report.Running, report.ShutOff)
		if report.Other > 0 {
			summary += fmt.Sprintf(", %d other", report.Other)
		}
		return summary + ")"
	}
}

func addTargetFlags(cmd *cobra.Command, groupFlag, vmFlag *string, ungrouped *bool) {
	cmd.Flags().StringVarP(groupFlag, "group", "g", "", "target VMs in a specific group")
	cmd.Flags().StringVar(vmFlag, "vm", "", "target a specific VM by name (including ungrouped VMs)")
	cmd.Flags().BoolVar(ungrouped, "ungrouped", false, "target all VMs not assigned to any group")
}

func validateTargetFlags(args []string, groupFlag, vmFlag string, ungroupedFlag, allowAll bool) error {
	selectors := 0
	if len(args) > 0 {
		selectors++
	}
	if groupFlag != "" {
		selectors++
	}
	if vmFlag != "" {
		selectors++
	}
	if ungroupedFlag {
		selectors++
	}

	if selectors > 1 {
		return errors.New("specify at most one of: positional <target>, --group, --vm, or --ungrouped")
	}
	if selectors == 0 && !allowAll {
		return errors.New("specify a target (<group|vm>), --group, --vm, or --ungrouped")
	}
	if groupFlag != "" {
		if err := metadata.ValidateGroupName(groupFlag); err != nil {
			return err
		}
	}
	if len(args) > 0 && args[0] == "" {
		return errors.New("target name cannot be empty")
	}
	return nil
}

func openTargetSelection(
	ctx context.Context,
	state *rootState,
	args []string,
	groupFlag, vmFlag string,
	ungroupedFlag, allowAll bool,
) (libvirt.Client, targetSelection, error) {
	if err := validateTargetFlags(args, groupFlag, vmFlag, ungroupedFlag, allowAll); err != nil {
		return nil, targetSelection{}, err
	}

	client, err := openClient(ctx, state)
	if err != nil {
		return nil, targetSelection{}, err
	}

	sel, err := resolveTargetSelection(ctx, client, args, groupFlag, vmFlag, ungroupedFlag, allowAll)
	if err != nil {
		_ = client.Close()
		return nil, targetSelection{}, err
	}

	return client, sel, nil
}

func resolveTargetSelection(
	ctx context.Context,
	client libvirt.Client,
	args []string,
	groupFlag, vmFlag string,
	ungroupedFlag, allowAll bool,
) (targetSelection, error) {
	switch {
	case groupFlag != "":
		domains, err := domainsInGroup(ctx, client, groupFlag)
		if err != nil {
			return targetSelection{}, err
		}
		return targetSelection{Name: groupFlag, Kind: "group", Domains: domains}, nil

	case vmFlag != "":
		dom, err := client.GetDomain(ctx, vmFlag)
		if err != nil {
			return targetSelection{}, err
		}
		if dom.Groups == nil {
			dom.Groups = []string{}
		}
		return targetSelection{Name: dom.Name, Kind: "vm", Domains: []libvirt.Domain{dom}}, nil

	case ungroupedFlag:
		allDomains, err := client.ListDomains(ctx)
		if err != nil {
			return targetSelection{}, err
		}
		matched := make([]libvirt.Domain, 0)
		for _, d := range allDomains {
			if len(d.Groups) == 0 {
				d.Groups = []string{}
				matched = append(matched, d)
			}
		}
		sort.Slice(matched, func(i, j int) bool {
			return matched[i].Name < matched[j].Name
		})
		if len(matched) == 0 && !allowAll {
			return targetSelection{}, fmt.Errorf("%w: no ungrouped VMs found", ErrTargetNotFound)
		}
		return targetSelection{Name: "ungrouped", Kind: "ungrouped", Domains: matched}, nil

	case len(args) > 0:
		target := args[0]
		allDomains, err := client.ListDomains(ctx)
		if err != nil {
			return targetSelection{}, err
		}
		groupMatches := make([]libvirt.Domain, 0)
		var vmMatch *libvirt.Domain
		for _, d := range allDomains {
			if d.Groups == nil {
				d.Groups = []string{}
			}
			if slices.Contains(d.Groups, target) {
				groupMatches = append(groupMatches, d)
			}
			if d.Name == target {
				domCopy := d
				vmMatch = &domCopy
			}
		}

		if len(groupMatches) > 0 && vmMatch != nil {
			return targetSelection{}, fmt.Errorf("%w: %q matches both a group (%d VMs) and a VM; use --group or --vm to disambiguate", ErrAmbiguousTarget, target, len(groupMatches))
		}
		if len(groupMatches) > 0 {
			sort.Slice(groupMatches, func(i, j int) bool {
				return groupMatches[i].Name < groupMatches[j].Name
			})
			return targetSelection{Name: target, Kind: "group", Domains: groupMatches}, nil
		}
		if vmMatch != nil {
			return targetSelection{Name: vmMatch.Name, Kind: "vm", Domains: []libvirt.Domain{*vmMatch}}, nil
		}
		return targetSelection{}, fmt.Errorf("%w: %s (no matching group or VM)", ErrTargetNotFound, target)

	default:
		allDomains, err := client.ListDomains(ctx)
		if err != nil {
			return targetSelection{}, err
		}
		for i := range allDomains {
			if allDomains[i].Groups == nil {
				allDomains[i].Groups = []string{}
			}
		}
		sort.Slice(allDomains, func(i, j int) bool {
			return allDomains[i].Name < allDomains[j].Name
		})
		return targetSelection{Name: "all", Kind: "all", Domains: allDomains}, nil
	}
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

func buildGroupStatusReport(sel targetSelection) groupStatusReport {
	report := groupStatusReport{
		Target:     sel.Name,
		TargetType: sel.Kind,
		Total:      len(sel.Domains),
		VMs:        sel.Domains,
	}
	if sel.Kind == "group" {
		report.Group = sel.Name
	}
	for _, d := range sel.Domains {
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

func renderLifecycleReport(state *rootState, sel targetSelection, action string, results []lifecycleResult) error {
	group := ""
	if sel.Kind == "group" {
		group = sel.Name
	}

	if state.jsonOut {
		if err := writeJSON(state.opts.Out, lifecycleReport{
			Target:     sel.Name,
			TargetType: sel.Kind,
			Group:      group,
			Action:     action,
			Results:    results,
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
