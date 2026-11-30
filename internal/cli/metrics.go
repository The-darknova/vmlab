package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"vmlab/internal/libvirt"
	"vmlab/internal/metadata"
)

const (
	defaultSampleInterval = 500 * time.Millisecond
	defaultProbePort      = 22
	defaultProbeTimeout   = 2 * time.Second
)

type probeResult struct {
	Port      int     `json:"port"`
	Status    string  `json:"status"`
	LatencyMs float64 `json:"latency_ms,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type domainMetrics struct {
	Name          string        `json:"name"`
	State         libvirt.State `json:"state"`
	Groups        []string      `json:"groups"`
	VCPUs         uint16        `json:"vcpus"`
	CPUPercent    *float64      `json:"cpu_percent"`
	MemoryUsedKiB uint64        `json:"memory_used_kib"`
	MemoryMaxKiB  uint64        `json:"memory_max_kib"`
	MemoryPercent float64       `json:"memory_percent"`
	IPs           []string      `json:"ips"`
	Probe         probeResult   `json:"probe"`
}

type statsSample struct {
	stats libvirt.DomainStats
	at    time.Time
	ok    bool
}

func defaultTCPProbe(ctx context.Context, addr string, timeout time.Duration) (time.Duration, error) {
	dialer := &net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	latency := time.Since(start)
	_ = conn.Close()
	return latency, nil
}

func (s *rootState) probeFunc() ProbeFunc {
	if s.opts.ProbeFunc != nil {
		return s.opts.ProbeFunc
	}
	return defaultTCPProbe
}

func newTopCmd(state *rootState) *cobra.Command {
	var (
		groupFlag    string
		runningOnly  bool
		interval     time.Duration
		port         int
		probeTimeout time.Duration
		noProbe      bool
	)

	cmd := &cobra.Command{
		Use:     "top [group]",
		Aliases: []string{"metrics"},
		GroupID: "core",
		Short:   "Inspect parallel VM CPU, memory, IPs, and TCP reachability",
		Long: `Collect live CPU utilization, memory usage, libvirt-discovered IP addresses,
and TCP port reachability across all VMs or a specific vmlab group in parallel.

CPU percentage is measured over --interval by sampling cumulative libvirt CPU
time twice across all running domains concurrently. Pass --interval 0 for an
instantaneous snapshot (CPU% reported as "-" / null). IP addresses are queried
across DHCP leases, QEMU guest agent, and ARP sources, and the primary IP is
probed on --port unless --no-probe is passed.`,
		Example: `  # Inspect all VMs with a 500ms CPU sample window and SSH port 22 probe
  vmlab top

  # Inspect only VMs in group lab using the metrics alias
  vmlab metrics lab

  # Show running VMs only and probe HTTP port 80
  vmlab top --running --port 80

  # Instant memory and IP snapshot without waiting for CPU delta or probing
  vmlab top --interval 0 --no-probe

  # Emit structured JSON metrics
  vmlab top lab --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			group, err := resolveTopGroup(args, groupFlag)
			if err != nil {
				return err
			}
			if interval < 0 {
				return errors.New("--interval must be greater than or equal to 0")
			}
			if port < 1 || port > 65535 {
				return errors.New("--port must be between 1 and 65535")
			}
			if probeTimeout <= 0 {
				return errors.New("--probe-timeout must be greater than 0")
			}

			ctx := cmd.Context()
			client, domains, err := openTargetDomains(ctx, state, group, runningOnly)
			if err != nil {
				return err
			}
			defer client.Close()

			if len(domains) == 0 {
				return renderEmptyMetrics(state, runningOnly)
			}

			metrics, err := collectDomainMetrics(ctx, client, domains, state.probeFunc(), interval, port, probeTimeout, noProbe)
			if err != nil {
				return err
			}

			if state.jsonOut {
				return writeJSON(state.opts.Out, metrics)
			}

			return renderMetricsTable(state, metrics, port, noProbe)
		},
	}

	cmd.Flags().StringVarP(&groupFlag, "group", "g", "", "filter VMs by group name")
	cmd.Flags().BoolVar(&runningOnly, "running", false, "only show running VMs")
	cmd.Flags().DurationVar(&interval, "interval", defaultSampleInterval, "CPU sampling window (0 skips second sample)")
	cmd.Flags().IntVar(&port, "port", defaultProbePort, "TCP port used for connectivity checks")
	cmd.Flags().DurationVar(&probeTimeout, "probe-timeout", defaultProbeTimeout, "maximum timeout for each TCP connectivity probe")
	cmd.Flags().BoolVar(&noProbe, "no-probe", false, "skip TCP connectivity checks")
	return cmd
}

func resolveTopGroup(args []string, groupFlag string) (string, error) {
	if len(args) > 0 && groupFlag != "" {
		return "", errors.New("positional [group] argument and --group flag cannot be used together")
	}
	group := groupFlag
	if len(args) > 0 {
		group = args[0]
	}
	if group != "" {
		if err := metadata.ValidateGroupName(group); err != nil {
			return "", err
		}
	}
	return group, nil
}

func openTargetDomains(ctx context.Context, state *rootState, group string, runningOnly bool) (libvirt.Client, []libvirt.Domain, error) {
	client, err := openClient(ctx, state)
	if err != nil {
		return nil, nil, err
	}

	var domains []libvirt.Domain
	if group != "" {
		domains, err = domainsInGroup(ctx, client, group)
	} else {
		domains, err = client.ListDomains(ctx)
		for i := range domains {
			if domains[i].Groups == nil {
				domains[i].Groups = []string{}
			}
		}
	}
	if err != nil {
		_ = client.Close()
		return nil, nil, err
	}

	if runningOnly {
		filtered := make([]libvirt.Domain, 0, len(domains))
		for _, d := range domains {
			if d.State == libvirt.StateRunning {
				filtered = append(filtered, d)
			}
		}
		domains = filtered
	}

	return client, domains, nil
}

func renderEmptyMetrics(state *rootState, runningOnly bool) error {
	if state.jsonOut {
		return writeJSON(state.opts.Out, []domainMetrics{})
	}
	if runningOnly {
		_, err := fmt.Fprintln(state.opts.Out, "No running VMs found.")
		return err
	}
	_, err := fmt.Fprintln(state.opts.Out, "No VMs found.")
	return err
}

func collectDomainMetrics(
	ctx context.Context,
	client libvirt.Client,
	domains []libvirt.Domain,
	probe ProbeFunc,
	interval time.Duration,
	port int,
	probeTimeout time.Duration,
	noProbe bool,
) ([]domainMetrics, error) {
	runningIndices := make([]int, 0, len(domains))
	for i, d := range domains {
		if d.State == libvirt.StateRunning {
			runningIndices = append(runningIndices, i)
		}
	}

	samples1 := make([]statsSample, len(domains))
	if len(runningIndices) > 0 {
		sampled := runConcurrent(ctx, runningIndices, func(ctx context.Context, idx int) statsSample {
			st, err := client.GetDomainStats(ctx, domains[idx].Name)
			return statsSample{stats: st, at: time.Now(), ok: err == nil}
		})
		for pos, idx := range runningIndices {
			samples1[idx] = sampled[pos]
		}

		if interval > 0 {
			if err := sleepWithContext(ctx, interval); err != nil {
				return nil, err
			}
		}
	}

	indices := make([]int, len(domains))
	for i := range domains {
		indices[i] = i
	}

	out := runConcurrent(ctx, indices, func(ctx context.Context, idx int) domainMetrics {
		d := domains[idx]

		if d.State != libvirt.StateRunning {
			probeStatus := "stopped"
			if noProbe {
				probeStatus = "skipped"
			}
			return domainMetrics{
				Name:         d.Name,
				State:        d.State,
				Groups:       d.Groups,
				VCPUs:        d.VCPUs,
				MemoryMaxKiB: d.MaxMemoryKiB,
				IPs:          []string{},
				Probe: probeResult{
					Port:   port,
					Status: probeStatus,
				},
			}
		}

		s1 := samples1[idx]

		latest := s1
		var cpuPct *float64
		if interval > 0 {
			st2, err := client.GetDomainStats(ctx, d.Name)
			t2 := time.Now()
			if err == nil {
				latest = statsSample{stats: st2, at: t2, ok: true}
				if s1.ok {
					v := computeCPUPercent(s1.stats.CPUTimeNs, st2.CPUTimeNs, t2.Sub(s1.at), st2.VCPUs)
					cpuPct = &v
				}
			}
		}

		memUsed := d.MemoryKiB
		memMax := d.MaxMemoryKiB
		vcpus := d.VCPUs
		if latest.ok {
			memUsed = latest.stats.MemoryUsedKiB
			if latest.stats.MemoryMaxKiB > 0 {
				memMax = latest.stats.MemoryMaxKiB
			}
			if latest.stats.VCPUs > 0 {
				vcpus = latest.stats.VCPUs
			}
		}

		ips, err := client.GetDomainIPs(ctx, d.Name)
		if err != nil || ips == nil {
			ips = []string{}
		}

		var pResult probeResult
		switch {
		case noProbe:
			pResult = probeResult{Port: port, Status: "skipped"}
		case len(ips) == 0:
			pResult = probeResult{Port: port, Status: "no-ip"}
		default:
			addr := net.JoinHostPort(ips[0], strconv.Itoa(port))
			lat, probeErr := probe(ctx, addr, probeTimeout)
			if probeErr != nil {
				pResult = probeResult{
					Port:   port,
					Status: "down",
					Error:  probeErr.Error(),
				}
			} else {
				pResult = probeResult{
					Port:      port,
					Status:    "up",
					LatencyMs: roundTenths(float64(lat.Microseconds()) / 1000.0),
				}
			}
		}

		return domainMetrics{
			Name:          d.Name,
			State:         d.State,
			Groups:        d.Groups,
			VCPUs:         vcpus,
			CPUPercent:    cpuPct,
			MemoryUsedKiB: memUsed,
			MemoryMaxKiB:  memMax,
			MemoryPercent: computeMemoryPercent(memUsed, memMax),
			IPs:           ips,
			Probe:         pResult,
		}
	})

	return out, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func computeCPUPercent(cpu1, cpu2 uint64, elapsed time.Duration, vcpus uint16) float64 {
	if elapsed <= 0 || vcpus == 0 || cpu2 < cpu1 {
		return 0
	}
	deltaNs := float64(cpu2 - cpu1)
	denom := float64(elapsed.Nanoseconds()) * float64(vcpus)
	if denom <= 0 {
		return 0
	}
	pct := (deltaNs / denom) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return roundTenths(pct)
}

func computeMemoryPercent(usedKiB, maxKiB uint64) float64 {
	if maxKiB == 0 {
		return 0
	}
	pct := (float64(usedKiB) / float64(maxKiB)) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return roundTenths(pct)
}

func roundTenths(v float64) float64 {
	return math.Round(v*10) / 10
}

func renderMetricsTable(state *rootState, metrics []domainMetrics, port int, noProbe bool) error {
	probeHeader := fmt.Sprintf("PROBE (%d)", port)
	if noProbe {
		probeHeader = "PROBE"
	}

	tw := tabwriter.NewWriter(state.opts.Out, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintf(tw, "NAME\tSTATE\tVCPU\tCPU%%\tMEMORY\tIP\t%s\n", probeHeader); err != nil {
		return err
	}

	for _, m := range metrics {
		cpuStr := "-"
		if m.CPUPercent != nil {
			cpuStr = fmt.Sprintf("%.1f%%", *m.CPUPercent)
		}
		memStr := fmt.Sprintf("%d / %d MiB", m.MemoryUsedKiB/1024, m.MemoryMaxKiB/1024)
		ipStr := "-"
		if len(m.IPs) > 0 {
			ipStr = m.IPs[0]
		}
		probeStr := m.Probe.Status
		if m.Probe.Status == "up" {
			probeStr = fmt.Sprintf("up (%.1fms)", m.Probe.LatencyMs)
		}

		if _, err := fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\t%s\t%s\n",
			m.Name,
			m.State,
			m.VCPUs,
			cpuStr,
			memStr,
			ipStr,
			probeStr,
		); err != nil {
			return err
		}
	}

	return tw.Flush()
}
