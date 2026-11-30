package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vmlab/internal/libvirt"
)

type fakeClient struct {
	mu                     sync.Mutex
	domains                []libvirt.Domain
	listErr                error
	closed                 bool
	startErr               map[string]error
	resumeErr              map[string]error
	shutdownErr            map[string]error
	destroyErr             map[string]error
	rebootErr              map[string]error
	resetErr               map[string]error
	shutdownPollsToShutOff map[string]int
	getCounts              map[string]int
	statsSeq               map[string][]libvirt.DomainStats
	statsIdx               map[string]int
	statsErr               map[string]error
	ips                    map[string][]string
	ipsErr                 map[string]error
}

func (f *fakeClient) ListDomains(_ context.Context) ([]libvirt.Domain, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]libvirt.Domain, len(f.domains))
	for i, d := range f.domains {
		d.Groups = slices.Clone(d.Groups)
		out[i] = d
	}
	return out, nil
}

func (f *fakeClient) GetDomain(_ context.Context, name string) (libvirt.Domain, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.getCounts == nil {
		f.getCounts = make(map[string]int)
	}
	f.getCounts[name]++

	for i := range f.domains {
		if f.domains[i].Name == name {
			if target, ok := f.shutdownPollsToShutOff[name]; ok && f.getCounts[name] >= target {
				f.domains[i].State = libvirt.StateShutOff
			}
			d := f.domains[i]
			d.Groups = slices.Clone(d.Groups)
			return d, nil
		}
	}
	return libvirt.Domain{}, fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) SetDomainGroups(_ context.Context, name string, groups []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for i := range f.domains {
		if f.domains[i].Name == name {
			if len(groups) == 0 {
				f.domains[i].Groups = []string{}
			} else {
				f.domains[i].Groups = slices.Clone(groups)
			}
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) StartDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.startErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			f.domains[i].State = libvirt.StateRunning
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) ResumeDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.resumeErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			f.domains[i].State = libvirt.StateRunning
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) ShutdownDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.shutdownErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			f.domains[i].State = libvirt.StateShutdown
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) DestroyDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.destroyErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			f.domains[i].State = libvirt.StateShutOff
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) RebootDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.rebootErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) ResetDomain(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.resetErr[name]; err != nil {
		return err
	}
	for i := range f.domains {
		if f.domains[i].Name == name {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeClient) GetDomainStats(_ context.Context, name string) (libvirt.DomainStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.statsErr[name]; err != nil {
		return libvirt.DomainStats{}, err
	}
	if seq := f.statsSeq[name]; len(seq) > 0 {
		if f.statsIdx == nil {
			f.statsIdx = make(map[string]int)
		}
		idx := f.statsIdx[name]
		if idx >= len(seq) {
			idx = len(seq) - 1
		}
		f.statsIdx[name]++
		return seq[idx], nil
	}
	for _, d := range f.domains {
		if d.Name == name {
			used := d.MemoryKiB
			if d.State == libvirt.StateShutOff {
				used = 0
			}
			return libvirt.DomainStats{
				State:         d.State,
				VCPUs:         d.VCPUs,
				MemoryUsedKiB: used,
				MemoryMaxKiB:  d.MaxMemoryKiB,
			}, nil
		}
	}
	return libvirt.DomainStats{}, fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) GetDomainIPs(_ context.Context, name string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.ipsErr[name]; err != nil {
		return nil, err
	}
	if ips, ok := f.ips[name]; ok {
		return slices.Clone(ips), nil
	}
	return []string{}, nil
}

func sampleDomains() []libvirt.Domain {
	return []libvirt.Domain{
		{
			Name:         "debian13",
			UUID:         "11111111-1111-1111-1111-111111111111",
			State:        libvirt.StateShutOff,
			Groups:       []string{},
			VCPUs:        2,
			MemoryKiB:    0,
			MaxMemoryKiB: 4194304,
		},
		{
			Name:         "ncortex-kali",
			UUID:         "22222222-2222-2222-2222-222222222222",
			State:        libvirt.StateRunning,
			Groups:       []string{"ncortex", "pentest"},
			VCPUs:        4,
			MemoryKiB:    8388608,
			MaxMemoryKiB: 8388608,
		},
	}
}

func TestLsTableOutput(t *testing.T) {
	t.Parallel()

	fc := &fakeClient{domains: sampleDomains()}
	var out, errOut bytes.Buffer
	cmd := NewRootCmd(Options{
		Out:     &out,
		ErrOut:  &errOut,
		Version: "0.1.0",
		ClientFactory: func(_ context.Context, uri string) (libvirt.Client, error) {
			if uri != "qemu:///system" {
				t.Fatalf("unexpected uri %q", uri)
			}
			return fc, nil
		},
	})
	cmd.SetArgs([]string{"ls"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if !fc.closed {
		t.Error("expected client.Close() to be called")
	}

	got := out.String()
	for _, want := range []string{
		"NAME", "STATE", "GROUPS", "VCPU", "MEMORY",
		"debian13", "shut off", "-", "4096 MiB",
		"ncortex-kali", "running", "ncortex,pentest", "8192 MiB",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}

func TestLsGroupFilter(t *testing.T) {
	t.Parallel()

	fc := &fakeClient{domains: sampleDomains()}
	var out bytes.Buffer
	cmd := NewRootCmd(Options{
		Out: &out,
		ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
			return fc, nil
		},
	})
	cmd.SetArgs([]string{"ls", "--group", "ncortex"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "ncortex-kali") {
		t.Errorf("expected ncortex-kali in output:\n%s", got)
	}
	if strings.Contains(got, "debian13") {
		t.Errorf("did not expect debian13 in filtered output:\n%s", got)
	}
}

func TestLsJSON(t *testing.T) {
	t.Parallel()

	t.Run("returns domain array", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"ls", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var decoded []libvirt.Domain
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out.String())
		}
		if len(decoded) != 2 {
			t.Fatalf("len(decoded) = %d, want 2", len(decoded))
		}
		if decoded[0].Groups == nil {
			t.Fatal("expected non-nil empty slice for ungrouped domain")
		}
	})

	t.Run("empty filter returns [] not null", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"ls", "--group", "nonexistent", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if strings.TrimSpace(out.String()) != "[]" {
			t.Fatalf("got JSON %q, want []", out.String())
		}
	})
}

func TestVersion(t *testing.T) {
	t.Parallel()

	t.Run("text output", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		cmd := NewRootCmd(Options{Out: &out, Version: "1.2.3"})
		cmd.SetArgs([]string{"version"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if got := strings.TrimSpace(out.String()); got != "vmlab 1.2.3" {
			t.Fatalf("got %q, want %q", got, "vmlab 1.2.3")
		}
	})

	t.Run("json output", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		cmd := NewRootCmd(Options{Out: &out, Version: "1.2.3"})
		cmd.SetArgs([]string{"version", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		var payload struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if payload.Version != "1.2.3" {
			t.Fatalf("got %q, want %q", payload.Version, "1.2.3")
		}
	})
}

func TestConnectionErrorPropagation(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("socket permission denied")
	var out bytes.Buffer
	cmd := NewRootCmd(Options{
		Out: &out,
		ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
			return nil, wantErr
		},
	})
	cmd.SetArgs([]string{"ls", "--uri", "qemu:///system"})

	err := cmd.Execute()
	if !errors.Is(err, wantErr) {
		t.Fatalf("got err %v, want %v", err, wantErr)
	}
}

func TestLsUngroupedAndMutualExclusion(t *testing.T) {
	t.Parallel()

	t.Run("ungrouped shows only domains without groups", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"ls", "--ungrouped"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		got := out.String()
		if !strings.Contains(got, "debian13") {
			t.Errorf("expected debian13 in ungrouped output:\n%s", got)
		}
		if strings.Contains(got, "ncortex-kali") {
			t.Errorf("did not expect grouped ncortex-kali in ungrouped output:\n%s", got)
		}
	})

	t.Run("ungrouped empty message", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: []libvirt.Domain{sampleDomains()[1]}}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"ls", "--ungrouped"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if strings.TrimSpace(out.String()) != "No ungrouped VMs found." {
			t.Fatalf("got %q, want No ungrouped VMs found.", out.String())
		}
	})

	t.Run("group and ungrouped are mutually exclusive", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		cmd := NewRootCmd(Options{Out: &out})
		cmd.SetArgs([]string{"ls", "--group", "ncortex", "--ungrouped"})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "cannot be used together") {
			t.Fatalf("got err %v, want mutual exclusion error", err)
		}
	})
}

func TestGroupAdd(t *testing.T) {
	t.Parallel()

	t.Run("adds new VM and is idempotent on existing member", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "add", "ncortex", "debian13", "ncortex-kali", "debian13"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		got := out.String()
		if !strings.Contains(got, `Added debian13 to group "ncortex".`) {
			t.Errorf("missing added line:\n%s", got)
		}
		if !strings.Contains(got, `ncortex-kali is already in group "ncortex".`) {
			t.Errorf("missing already-in-group line:\n%s", got)
		}
		if !slices.Equal(fc.domains[0].Groups, []string{"ncortex"}) {
			t.Fatalf("debian13 groups = %v, want [ncortex]", fc.domains[0].Groups)
		}
	})

	t.Run("json output", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "add", "lab", "debian13", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var payload struct {
			Group     string   `json:"group"`
			Added     []string `json:"added"`
			Unchanged []string `json:"unchanged"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if payload.Group != "lab" || !slices.Equal(payload.Added, []string{"debian13"}) || payload.Unchanged == nil || len(payload.Unchanged) != 0 {
			t.Fatalf("unexpected payload: %+v", payload)
		}
	})

	t.Run("invalid group name fails", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "add", "-invalid", "debian13"})

		if err := cmd.Execute(); err == nil {
			t.Fatal("expected error for invalid group name")
		}
	})

	t.Run("nonexistent VM fails before any mutation", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "add", "lab", "debian13", "does-not-exist"})

		err := cmd.Execute()
		if !errors.Is(err, libvirt.ErrDomainNotFound) {
			t.Fatalf("got err %v, want ErrDomainNotFound", err)
		}
		if len(fc.domains[0].Groups) != 0 {
			t.Fatalf("expected zero mutations on debian13, got %v", fc.domains[0].Groups)
		}
	})
}

func TestGroupRm(t *testing.T) {
	t.Parallel()

	t.Run("removes member and leaves empty groups on last group removal", func(t *testing.T) {
		t.Parallel()
		domains := sampleDomains()
		domains[0].Groups = []string{"lab"}
		fc := &fakeClient{domains: domains}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "rm", "lab", "debian13", "ncortex-kali"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		got := out.String()
		if !strings.Contains(got, `Removed debian13 from group "lab".`) {
			t.Errorf("missing removed line:\n%s", got)
		}
		if !strings.Contains(got, `ncortex-kali is not in group "lab".`) {
			t.Errorf("missing not-in-group line:\n%s", got)
		}
		if len(fc.domains[0].Groups) != 0 {
			t.Fatalf("expected debian13 groups to be empty, got %v", fc.domains[0].Groups)
		}
	})

	t.Run("json output", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "rm", "ncortex", "ncortex-kali", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var payload struct {
			Group     string   `json:"group"`
			Removed   []string `json:"removed"`
			Unchanged []string `json:"unchanged"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if payload.Group != "ncortex" || !slices.Equal(payload.Removed, []string{"ncortex-kali"}) || payload.Unchanged == nil || len(payload.Unchanged) != 0 {
			t.Fatalf("unexpected payload: %+v", payload)
		}
		if !slices.Equal(fc.domains[1].Groups, []string{"pentest"}) {
			t.Fatalf("remaining groups = %v, want [pentest]", fc.domains[1].Groups)
		}
	})
}

func TestGroupLs(t *testing.T) {
	t.Parallel()

	t.Run("table output with running count and members", func(t *testing.T) {
		t.Parallel()
		domains := sampleDomains()
		domains[0].Groups = []string{"ncortex"}
		fc := &fakeClient{domains: domains}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "ls"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		got := out.String()
		for _, want := range []string{
			"GROUP", "VMS", "RUNNING", "MEMBERS",
			"ncortex", "2", "1", "debian13,ncortex-kali",
			"pentest", "1", "1", "ncortex-kali",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("json output and empty groups", func(t *testing.T) {
		t.Parallel()
		domains := []libvirt.Domain{sampleDomains()[0]}
		fc := &fakeClient{domains: domains}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "ls", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if strings.TrimSpace(out.String()) != "[]" {
			t.Fatalf("got %q, want []", out.String())
		}
	})

	t.Run("text empty message", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: []libvirt.Domain{sampleDomains()[0]}}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"group", "ls"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if strings.TrimSpace(out.String()) != "No groups found." {
			t.Fatalf("got %q, want No groups found.", out.String())
		}
	})
}

func TestHelpOutput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		contains []string
		excludes []string
		order    []string
	}{
		{
			name: "root --help",
			args: []string{"--help"},
			contains: []string{
				"Core Commands:",
				"Additional Commands:",
				"Examples:",
				"VMLAB_URI",
				"https://the-darknova.github.io/vmlab/xmlns/v1",
			},
			order: []string{"Flags:", "Connection URI precedence:", "Examples:"},
		},
		{
			name: "root help subcommand",
			args: []string{"help"},
			contains: []string{
				"Core Commands:",
				"Additional Commands:",
				"Examples:",
				"VMLAB_URI",
				"https://the-darknova.github.io/vmlab/xmlns/v1",
			},
			order: []string{"Flags:", "Connection URI precedence:", "Examples:"},
		},
		{
			name: "ls --help",
			args: []string{"ls", "--help"},
			contains: []string{
				"Examples:",
				"--group",
				"--ungrouped",
				"mutually exclusive",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "group --help",
			args: []string{"group", "--help"},
			contains: []string{
				"Examples:",
				"1-64",
				"add",
				"rm",
				"ls",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "group add --help",
			args: []string{"group", "add", "--help"},
			contains: []string{
				"Examples:",
				"idempotent",
				"1-64",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "group rm --help",
			args: []string{"group", "rm", "--help"},
			contains: []string{
				"Examples:",
				"cleans up",
				"idempotent",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "group ls --help",
			args: []string{"group", "ls", "--help"},
			contains: []string{
				"Examples:",
				"--json",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "version --help",
			args: []string{"version", "--help"},
			contains: []string{
				"Examples:",
				"--json",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "start --help",
			args: []string{"start", "--help"},
			contains: []string{
				"Examples:",
				"already running",
				"concurrently",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "stop --help",
			args: []string{"stop", "--help"},
			contains: []string{
				"Examples:",
				"--force",
				"--wait",
				"--timeout",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Flags:", "Global Flags:", "Examples:"},
		},
		{
			name: "restart --help",
			args: []string{"restart", "--help"},
			contains: []string{
				"Examples:",
				"--force",
				"reboot",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Flags:", "Global Flags:", "Examples:"},
		},
		{
			name: "status --help",
			args: []string{"status", "--help"},
			contains: []string{
				"Examples:",
				"--json",
				"summary",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Global Flags:", "Examples:"},
		},
		{
			name: "top --help",
			args: []string{"top", "--help"},
			contains: []string{
				"Examples:",
				"--group",
				"--running",
				"--interval",
				"--port",
				"--probe-timeout",
				"--no-probe",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Flags:", "Global Flags:", "Examples:"},
		},
		{
			name: "metrics --help",
			args: []string{"metrics", "--help"},
			contains: []string{
				"Examples:",
				"--interval",
				"--no-probe",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Flags:", "Global Flags:", "Examples:"},
		},
		{
			name: "ssh --help",
			args: []string{"ssh", "--help"},
			contains: []string{
				"Examples:",
				"--user",
				"--port",
				"--identity",
				"--print-ip",
			},
			excludes: []string{"Connection URI precedence:"},
			order:    []string{"Flags:", "Global Flags:", "Examples:"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			cmd := NewRootCmd(Options{
				Out:     &out,
				ErrOut:  &errOut,
				Version: "0.1.0",
			})
			cmd.SetArgs(tc.args)

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			got := out.String()
			for _, want := range tc.contains {
				if !strings.Contains(got, want) {
					t.Fatalf("%s help output missing %q\nfull output:\n%s", tc.name, want, got)
				}
			}
			for _, forbid := range tc.excludes {
				if strings.Contains(got, forbid) {
					t.Fatalf("%s help output unexpectedly contained %q\nfull output:\n%s", tc.name, forbid, got)
				}
			}
			prev := -1
			for _, section := range tc.order {
				idx := strings.Index(got, section)
				if idx == -1 {
					t.Fatalf("%s help output missing ordered section %q\nfull output:\n%s", tc.name, section, got)
				}
				if idx <= prev {
					t.Fatalf("%s section %q appeared out of order (index %d <= %d)\nfull output:\n%s", tc.name, section, idx, prev, got)
				}
				prev = idx
			}
		})
	}
}

func groupSampleDomains() []libvirt.Domain {
	return []libvirt.Domain{
		{
			Name:         "debian13",
			UUID:         "11111111-1111-1111-1111-111111111111",
			State:        libvirt.StateShutOff,
			Groups:       []string{"lab"},
			VCPUs:        2,
			MemoryKiB:    0,
			MaxMemoryKiB: 4194304,
		},
		{
			Name:         "ncortex-kali",
			UUID:         "22222222-2222-2222-2222-222222222222",
			State:        libvirt.StateRunning,
			Groups:       []string{"lab", "pentest"},
			VCPUs:        4,
			MemoryKiB:    8388608,
			MaxMemoryKiB: 8388608,
		},
		{
			Name:         "ncortex-win10",
			UUID:         "33333333-3333-3333-3333-333333333333",
			State:        libvirt.StatePaused,
			Groups:       []string{"lab"},
			VCPUs:        4,
			MemoryKiB:    4194304,
			MaxMemoryKiB: 4194304,
		},
	}
}

func TestStartGroup(t *testing.T) {
	t.Parallel()

	t.Run("starts shut off VM and skips already running VM", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()[:2]}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"start", "lab"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if !fc.closed {
			t.Error("expected client.Close() to be called")
		}
		got := out.String()
		for _, want := range []string{
			"VM", "ACTION", "STATUS", "STATE", "MESSAGE",
			"debian13", "start", "ok", "running",
			"ncortex-kali", "skipped", "already running",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("json output and partial failure still emits valid JSON", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: groupSampleDomains()[:2],
			startErr: map[string]error{
				"debian13": errors.New("insufficient memory"),
			},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"start", "lab", "--json"})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "1 of 2 VMs failed during start") {
			t.Fatalf("got err %v, want partial failure summary", err)
		}

		var report lifecycleReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out.String())
		}
		if report.Group != "lab" || report.Action != "start" || len(report.Results) != 2 {
			t.Fatalf("unexpected report: %+v", report)
		}
		if report.Results[0].VM != "debian13" || report.Results[0].Status != "error" || !strings.Contains(report.Results[0].Message, "insufficient memory") {
			t.Fatalf("unexpected first result: %+v", report.Results[0])
		}
		if report.Results[1].VM != "ncortex-kali" || report.Results[1].Status != "skipped" {
			t.Fatalf("unexpected second result: %+v", report.Results[1])
		}
	})

	t.Run("nonexistent target returns ErrTargetNotFound and --group returns ErrGroupNotFound", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"start", "missing"})

		err := cmd.Execute()
		if !errors.Is(err, ErrTargetNotFound) {
			t.Fatalf("got err %v, want ErrTargetNotFound", err)
		}
		if !fc.closed {
			t.Error("expected client.Close() to be called on target lookup error")
		}

		cmdGroup := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return &fakeClient{domains: groupSampleDomains()}, nil
			},
		})
		cmdGroup.SetArgs([]string{"start", "--group", "missing"})
		if err := cmdGroup.Execute(); !errors.Is(err, ErrGroupNotFound) {
			t.Fatalf("got err %v, want ErrGroupNotFound", err)
		}
	})

	t.Run("invalid --group name fails before connecting", func(t *testing.T) {
		t.Parallel()
		called := false
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				called = true
				return nil, nil
			},
		})
		cmd.SetArgs([]string{"start", "--group", "-bad"})

		if err := cmd.Execute(); err == nil {
			t.Fatal("expected invalid group error")
		}
		if called {
			t.Fatal("ClientFactory should not be called for invalid group name")
		}
	})
}

func TestStopGroup(t *testing.T) {
	t.Parallel()

	t.Run("graceful stop sends shutdown signal and skips shut off VM", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()[:2]}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"stop", "lab"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		got := out.String()
		for _, want := range []string{
			"debian13", "skipped", "already shut off",
			"ncortex-kali", "ok", "shutdown signal sent",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("force stop destroys running VM and reports json", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()[:2]}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"stop", "lab", "--force", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var report lifecycleReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if report.Action != "force-stop" {
			t.Fatalf("got action %q, want force-stop", report.Action)
		}
		if report.Results[1].Status != "ok" || report.Results[1].State != libvirt.StateShutOff {
			t.Fatalf("unexpected force-stop result: %+v", report.Results[1])
		}
	})

	t.Run("wait polls until VM reaches shut off", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{groupSampleDomains()[1]},
			shutdownPollsToShutOff: map[string]int{
				"ncortex-kali": 3,
			},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out:          &out,
			PollInterval: time.Millisecond,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"stop", "lab", "--wait", "--timeout", "200ms", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var report lifecycleReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if report.Results[0].Status != "ok" || report.Results[0].State != libvirt.StateShutOff {
			t.Fatalf("unexpected wait result: %+v", report.Results[0])
		}
	})

	t.Run("wait timeout reports error", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{groupSampleDomains()[1]},
			shutdownPollsToShutOff: map[string]int{
				"ncortex-kali": 999999,
			},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out:          &out,
			PollInterval: 2 * time.Millisecond,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"stop", "lab", "--wait", "--timeout", "15ms", "--json"})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "1 of 1 VMs failed during stop") {
			t.Fatalf("got err %v, want timeout failure", err)
		}

		var report lifecycleReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if report.Results[0].Status != "error" || !strings.Contains(report.Results[0].Message, "timed out") {
			t.Fatalf("unexpected timeout result: %+v", report.Results[0])
		}
	})

	t.Run("timeout <= 0 is rejected before connecting", func(t *testing.T) {
		t.Parallel()
		called := false
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				called = true
				return nil, nil
			},
		})
		cmd.SetArgs([]string{"stop", "lab", "--timeout", "0s"})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "--timeout") {
			t.Fatalf("got err %v, want --timeout validation error", err)
		}
		if called {
			t.Fatal("ClientFactory should not be called on invalid --timeout")
		}
	})
}

func TestRestartGroup(t *testing.T) {
	t.Parallel()

	t.Run("graceful reboot skips shut off VM and restarts running VM", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()[:2]}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"restart", "lab"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		got := out.String()
		for _, want := range []string{
			"debian13", "restart", "skipped", "not running",
			"ncortex-kali", "ok", "running",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("force reset handles partial failure and emits JSON", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: groupSampleDomains()[:2],
			resetErr: map[string]error{
				"ncortex-kali": errors.New("reset unsupported"),
			},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"restart", "lab", "--force", "--json"})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "1 of 2 VMs failed during force-restart") {
			t.Fatalf("got err %v, want force-restart failure", err)
		}

		var report lifecycleReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if report.Action != "force-restart" {
			t.Fatalf("got action %q, want force-restart", report.Action)
		}
		if report.Results[0].Status != "skipped" || report.Results[1].Status != "error" {
			t.Fatalf("unexpected results: %+v", report.Results)
		}
	})
}

func TestStatusGroup(t *testing.T) {
	t.Parallel()

	t.Run("text summary and table includes other states", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"status", "lab"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		got := out.String()
		for _, want := range []string{
			"Group: lab (3 total: 1 running, 1 shut off, 1 other)",
			"NAME", "STATE", "VCPU", "MEMORY", "GROUPS",
			"debian13", "shut off", "4096 MiB", "lab",
			"ncortex-kali", "running", "8192 MiB", "lab,pentest",
			"ncortex-win10", "paused", "4096 MiB",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("json output matches counts and VM list", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"status", "lab", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		var report groupStatusReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if report.Group != "lab" || report.Total != 3 || report.Running != 1 || report.ShutOff != 1 || report.Other != 1 {
			t.Fatalf("unexpected counts: %+v", report)
		}
		if len(report.VMs) != 3 {
			t.Fatalf("len(VMs) = %d, want 3", len(report.VMs))
		}
	})

	t.Run("nonexistent target returns ErrTargetNotFound and --group returns ErrGroupNotFound", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"status", "empty"})

		err := cmd.Execute()
		if !errors.Is(err, ErrTargetNotFound) {
			t.Fatalf("got err %v, want ErrTargetNotFound", err)
		}

		cmdGroup := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return &fakeClient{domains: groupSampleDomains()}, nil
			},
		})
		cmdGroup.SetArgs([]string{"status", "--group", "empty"})
		if err := cmdGroup.Execute(); !errors.Is(err, ErrGroupNotFound) {
			t.Fatalf("got err %v, want ErrGroupNotFound", err)
		}
	})
}

func TestTopCommand(t *testing.T) {
	t.Parallel()

	t.Run("table output with CPU, memory, IP, and TCP probe", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			statsSeq: map[string][]libvirt.DomainStats{
				"ncortex-kali": {
					{
						State:         libvirt.StateRunning,
						VCPUs:         4,
						CPUTimeNs:     1_000_000_000,
						MemoryUsedKiB: 2_097_152,
						MemoryMaxKiB:  8_388_608,
					},
					{
						State:         libvirt.StateRunning,
						VCPUs:         4,
						CPUTimeNs:     1_020_000_000,
						MemoryUsedKiB: 2_097_152,
						MemoryMaxKiB:  8_388_608,
					},
				},
			},
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42", "fd00::42"},
			},
		}

		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			ProbeFunc: func(_ context.Context, addr string, _ time.Duration) (time.Duration, error) {
				if addr != "192.168.122.42:22" {
					return 0, fmt.Errorf("unexpected probe target %q", addr)
				}
				return 1450 * time.Microsecond, nil
			},
		})
		cmd.SetArgs([]string{"top", "--interval", "10ms"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if !fc.closed {
			t.Error("expected client.Close() to be called")
		}

		got := out.String()
		for _, want := range []string{
			"NAME", "STATE", "VCPU", "CPU%", "MEMORY", "IP", "PROBE (22)",
			"debian13", "shut off", "-", "0 / 4096 MiB", "stopped",
			"ncortex-kali", "running", "2048 / 8192 MiB", "192.168.122.42", "up (1.5ms)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("metrics alias and group filtering work", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42"},
			},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			ProbeFunc: func(_ context.Context, _ string, _ time.Duration) (time.Duration, error) {
				return time.Millisecond, nil
			},
		})
		cmd.SetArgs([]string{"metrics", "ncortex", "--interval", "0"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		got := out.String()
		if !strings.Contains(got, "ncortex-kali") || strings.Contains(got, "debian13") {
			t.Fatalf("unexpected filtered output:\n%s", got)
		}
	})

	t.Run("running filter and empty JSON array", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{sampleDomains()[0]},
		}
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"top", "--running", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if strings.TrimSpace(out.String()) != "[]" {
			t.Fatalf("got %q, want []", out.String())
		}
	})

	t.Run("probe states no-probe down and no-ip plus interval 0 json", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{
				{
					Name:         "vm-down",
					State:        libvirt.StateRunning,
					Groups:       []string{"lab"},
					VCPUs:        2,
					MaxMemoryKiB: 2048 * 1024,
				},
				{
					Name:         "vm-noip",
					State:        libvirt.StateRunning,
					Groups:       []string{"lab"},
					VCPUs:        2,
					MaxMemoryKiB: 2048 * 1024,
				},
			},
			ips: map[string][]string{
				"vm-down": {"192.168.122.99"},
			},
		}

		t.Run("down and no-ip in JSON with interval 0", func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			cmd := NewRootCmd(Options{
				Out: &out,
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
				ProbeFunc: func(_ context.Context, addr string, _ time.Duration) (time.Duration, error) {
					return 0, errors.New("connection refused")
				},
			})
			cmd.SetArgs([]string{"top", "--group", "lab", "--interval", "0", "--port", "2222", "--json"})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			var decoded []domainMetrics
			if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, out.String())
			}
			if len(decoded) != 2 {
				t.Fatalf("len(decoded) = %d, want 2", len(decoded))
			}
			if decoded[0].CPUPercent != nil {
				t.Errorf("expected nil CPUPercent when --interval 0, got %v", *decoded[0].CPUPercent)
			}
			if decoded[0].Probe.Status != "down" || decoded[0].Probe.Port != 2222 || !strings.Contains(decoded[0].Probe.Error, "connection refused") {
				t.Errorf("unexpected vm-down probe: %+v", decoded[0].Probe)
			}
			if decoded[1].Probe.Status != "no-ip" || decoded[1].IPs == nil || len(decoded[1].IPs) != 0 {
				t.Errorf("unexpected vm-noip record: %+v", decoded[1])
			}
		})

		t.Run("no-probe skips dial", func(t *testing.T) {
			t.Parallel()
			probed := false
			var out bytes.Buffer
			cmd := NewRootCmd(Options{
				Out: &out,
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
				ProbeFunc: func(_ context.Context, _ string, _ time.Duration) (time.Duration, error) {
					probed = true
					return 0, nil
				},
			})
			cmd.SetArgs([]string{"top", "--group", "lab", "--interval", "0", "--no-probe"})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}
			if probed {
				t.Fatal("ProbeFunc should not be called when --no-probe is set")
			}
			got := out.String()
			if !strings.Contains(got, "PROBE") || !strings.Contains(got, "skipped") {
				t.Fatalf("expected skipped probe output:\n%s", got)
			}
		})
	})

	t.Run("validation errors fail before connecting", func(t *testing.T) {
		t.Parallel()
		badArgs := [][]string{
			{"top", "lab", "--group", "lab"},
			{"top", "-badgroup"},
			{"top", "--interval", "-1s"},
			{"top", "--port", "0"},
			{"top", "--port", "70000"},
			{"top", "--probe-timeout", "0s"},
		}
		for _, args := range badArgs {
			called := false
			cmd := NewRootCmd(Options{
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					called = true
					return nil, nil
				},
			})
			cmd.SetArgs(args)
			if err := cmd.Execute(); err == nil {
				t.Errorf("expected error for args %v", args)
			}
			if called {
				t.Errorf("ClientFactory unexpectedly called for args %v", args)
			}
		}
	})

	t.Run("nonexistent target returns ErrTargetNotFound and --group returns ErrGroupNotFound", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: sampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"top", "nonexistent"})

		err := cmd.Execute()
		if !errors.Is(err, ErrTargetNotFound) {
			t.Fatalf("got err %v, want ErrTargetNotFound", err)
		}

		cmdGroup := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return &fakeClient{domains: sampleDomains()}, nil
			},
		})
		cmdGroup.SetArgs([]string{"top", "--group", "nonexistent"})
		if err := cmdGroup.Execute(); !errors.Is(err, ErrGroupNotFound) {
			t.Fatalf("got err %v, want ErrGroupNotFound", err)
		}
	})
}

func TestSSHCommand(t *testing.T) {
	t.Parallel()

	t.Run("resolves primary IPv4 invokes SSHRunner and closes client before running", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42", "fd00::42"},
			},
		}

		var gotArgs []string
		var clientClosedBeforeSSH bool
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			SSHRunner: func(_ context.Context, args []string) error {
				fc.mu.Lock()
				clientClosedBeforeSSH = fc.closed
				fc.mu.Unlock()
				gotArgs = slices.Clone(args)
				return nil
			},
		})
		cmd.SetArgs([]string{"ssh", "ncortex-kali"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if !clientClosedBeforeSSH {
			t.Error("expected libvirt client to be closed before launching SSHRunner")
		}
		if !slices.Equal(gotArgs, []string{"192.168.122.42"}) {
			t.Fatalf("ssh args = %v, want [192.168.122.42]", gotArgs)
		}
	})

	t.Run("supports user@vm syntax, flags, and passthrough args after --", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42"},
			},
		}

		var gotArgs []string
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			SSHRunner: func(_ context.Context, args []string) error {
				gotArgs = slices.Clone(args)
				return nil
			},
		})
		cmd.SetArgs([]string{
			"ssh", "kali@ncortex-kali",
			"-p", "2222",
			"-i", "/tmp/id_lab",
			"--", "-L", "8080:localhost:80", "uptime",
		})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		want := []string{"-p", "2222", "-i", "/tmp/id_lab", "kali@192.168.122.42", "-L", "8080:localhost:80", "uptime"}
		if !slices.Equal(gotArgs, want) {
			t.Fatalf("ssh args = %v, want %v", gotArgs, want)
		}
	})

	t.Run("print-ip outputs primary IP without calling SSHRunner", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42", "fd00::42"},
			},
		}
		ranSSH := false
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			SSHRunner: func(_ context.Context, _ []string) error {
				ranSSH = true
				return nil
			},
		})
		cmd.SetArgs([]string{"ssh", "ncortex-kali", "--print-ip"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if ranSSH {
			t.Fatal("SSHRunner should not be called when --print-ip is set")
		}
		if strings.TrimSpace(out.String()) != "192.168.122.42" {
			t.Fatalf("got %q, want 192.168.122.42", out.String())
		}
	})

	t.Run("json output emits target metadata and command without calling SSHRunner", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: sampleDomains(),
			ips: map[string][]string{
				"ncortex-kali": {"192.168.122.42", "fd00::42"},
			},
		}
		ranSSH := false
		var out bytes.Buffer
		cmd := NewRootCmd(Options{
			Out: &out,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
			SSHRunner: func(_ context.Context, _ []string) error {
				ranSSH = true
				return nil
			},
		})
		cmd.SetArgs([]string{"ssh", "ncortex-kali", "--user", "kali", "--json"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}
		if ranSSH {
			t.Fatal("SSHRunner should not be called when --json is set")
		}

		var report sshTargetReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out.String())
		}
		if report.VM != "ncortex-kali" || report.IP != "192.168.122.42" || report.User != "kali" || report.Port != 22 {
			t.Fatalf("unexpected report: %+v", report)
		}
		if !slices.Equal(report.IPs, []string{"192.168.122.42", "fd00::42"}) {
			t.Fatalf("unexpected IPs: %v", report.IPs)
		}
		if !slices.Equal(report.Command, []string{"ssh", "kali@192.168.122.42"}) {
			t.Fatalf("unexpected Command: %v", report.Command)
		}
	})

	t.Run("error cases for state, missing IP, missing VM, and bad flags", func(t *testing.T) {
		t.Parallel()

		t.Run("shut off VM fails", func(t *testing.T) {
			t.Parallel()
			fc := &fakeClient{domains: sampleDomains()}
			cmd := NewRootCmd(Options{
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
			})
			cmd.SetArgs([]string{"ssh", "debian13"})

			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), "is not running") {
				t.Fatalf("got err %v, want not running error", err)
			}
			if !fc.closed {
				t.Error("expected client.Close() to be called")
			}
		})

		t.Run("nonexistent VM returns ErrDomainNotFound", func(t *testing.T) {
			t.Parallel()
			fc := &fakeClient{domains: sampleDomains()}
			cmd := NewRootCmd(Options{
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
			})
			cmd.SetArgs([]string{"ssh", "missing"})

			err := cmd.Execute()
			if !errors.Is(err, libvirt.ErrDomainNotFound) {
				t.Fatalf("got err %v, want ErrDomainNotFound", err)
			}
		})

		t.Run("running VM without discovered IP fails", func(t *testing.T) {
			t.Parallel()
			fc := &fakeClient{domains: sampleDomains()}
			cmd := NewRootCmd(Options{
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
			})
			cmd.SetArgs([]string{"ssh", "ncortex-kali"})

			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), "no IP address found") {
				t.Fatalf("got err %v, want no IP error", err)
			}
		})

		t.Run("pre-connect validation errors", func(t *testing.T) {
			t.Parallel()
			badArgs := [][]string{
				{"ssh", "kali@ncortex-kali", "--user", "root"},
				{"ssh", "@ncortex-kali"},
				{"ssh", "kali@"},
				{"ssh", ""},
				{"ssh", "ncortex-kali", "--port", "0"},
				{"ssh", "ncortex-kali", "--port", "70000"},
			}
			for _, args := range badArgs {
				called := false
				cmd := NewRootCmd(Options{
					ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
						called = true
						return nil, nil
					},
				})
				cmd.SetArgs(args)
				if err := cmd.Execute(); err == nil {
					t.Errorf("expected error for args %v", args)
				}
				if called {
					t.Errorf("ClientFactory should not be called for args %v", args)
				}
			}
		})
	})
}

func TestUngroupedSingleVMAndRaceLifecycle(t *testing.T) {
	t.Parallel()

	t.Run("start stop restart status and top work on ungrouped single VM via positional and --vm", func(t *testing.T) {
		t.Parallel()
		domains := sampleDomains() // debian13 is ungrouped & shut off; ncortex-kali is grouped & running
		fc := &fakeClient{domains: domains}

		run := func(args ...string) (string, error) {
			var out bytes.Buffer
			cmd := NewRootCmd(Options{
				Out: &out,
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					return fc, nil
				},
			})
			cmd.SetArgs(args)
			err := cmd.Execute()
			return out.String(), err
		}

		// status on ungrouped VM via positional name
		got, err := run("status", "debian13")
		if err != nil {
			t.Fatalf("status debian13 failed: %v", err)
		}
		if !strings.Contains(got, "VM: debian13 (shut off)") {
			t.Fatalf("unexpected status output:\n%s", got)
		}

		// top on ungrouped VM via --vm and via --ungrouped
		got, err = run("top", "debian13", "--interval", "0")
		if err != nil {
			t.Fatalf("top debian13 failed: %v", err)
		}
		if !strings.Contains(got, "debian13") || strings.Contains(got, "ncortex-kali") {
			t.Fatalf("unexpected top debian13 output:\n%s", got)
		}

		got, err = run("top", "--ungrouped", "--interval", "0")
		if err != nil {
			t.Fatalf("top --ungrouped failed: %v", err)
		}
		if !strings.Contains(got, "debian13") || strings.Contains(got, "ncortex-kali") {
			t.Fatalf("unexpected top --ungrouped output:\n%s", got)
		}

		// start ungrouped VM via positional name
		got, err = run("start", "debian13", "--json")
		if err != nil {
			t.Fatalf("start debian13 failed: %v", err)
		}
		var rep lifecycleReport
		if err := json.Unmarshal([]byte(got), &rep); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, got)
		}
		if rep.Target != "debian13" || rep.TargetType != "vm" || rep.Group != "" || rep.Results[0].Status != "ok" {
			t.Fatalf("unexpected start VM report: %+v", rep)
		}

		// restart via --vm
		got, err = run("restart", "--vm", "debian13")
		if err != nil {
			t.Fatalf("restart --vm debian13 failed: %v", err)
		}
		if !strings.Contains(got, "debian13") || !strings.Contains(got, "ok") {
			t.Fatalf("unexpected restart output:\n%s", got)
		}

		// stop via --ungrouped --force
		got, err = run("stop", "--ungrouped", "--force")
		if err != nil {
			t.Fatalf("stop --ungrouped --force failed: %v", err)
		}
		if !strings.Contains(got, "debian13") || !strings.Contains(got, "shut off") || strings.Contains(got, "ncortex-kali") {
			t.Fatalf("unexpected stop --ungrouped output:\n%s", got)
		}
	})

	t.Run("ambiguous target returns ErrAmbiguousTarget and --group/--vm disambiguate", func(t *testing.T) {
		t.Parallel()
		domains := []libvirt.Domain{
			{Name: "alpha", State: libvirt.StateShutOff, Groups: []string{"lab"}, VCPUs: 2, MaxMemoryKiB: 2048 * 1024},
			{Name: "beta", State: libvirt.StateShutOff, Groups: []string{"alpha"}, VCPUs: 2, MaxMemoryKiB: 2048 * 1024},
		}
		fc := &fakeClient{domains: domains}

		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"status", "alpha"})
		err := cmd.Execute()
		if !errors.Is(err, ErrAmbiguousTarget) {
			t.Fatalf("got err %v, want ErrAmbiguousTarget", err)
		}

		var outGroup bytes.Buffer
		cmdGroup := NewRootCmd(Options{
			Out: &outGroup,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmdGroup.SetArgs([]string{"status", "--group", "alpha"})
		if err := cmdGroup.Execute(); err != nil {
			t.Fatalf("status --group alpha failed: %v", err)
		}
		if !strings.Contains(outGroup.String(), "beta") || strings.Contains(outGroup.String(), "alpha  ") {
			t.Fatalf("expected only group alpha member beta:\n%s", outGroup.String())
		}

		var outVM bytes.Buffer
		cmdVM := NewRootCmd(Options{
			Out: &outVM,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmdVM.SetArgs([]string{"status", "--vm", "alpha"})
		if err := cmdVM.Execute(); err != nil {
			t.Fatalf("status --vm alpha failed: %v", err)
		}
		if !strings.Contains(outVM.String(), "VM: alpha (shut off)") {
			t.Fatalf("expected VM alpha status:\n%s", outVM.String())
		}
	})

	t.Run("TOCTOU ErrDomainNotRunning and ErrDomainAlreadyRunning are treated as idempotent skips", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{
				{Name: "vm-a", State: libvirt.StateShutOff, Groups: []string{"mix"}},
				{Name: "vm-b", State: libvirt.StateRunning, Groups: []string{"mix"}},
				{Name: "vm-c", State: libvirt.StateRunning, Groups: []string{"mix"}},
			},
			shutdownErr: map[string]error{
				"vm-b": fmt.Errorf("%w: vm-b", libvirt.ErrDomainNotRunning),
			},
			destroyErr: map[string]error{
				"vm-c": fmt.Errorf("%w: vm-c", libvirt.ErrDomainNotRunning),
			},
			startErr: map[string]error{
				"vm-a": fmt.Errorf("%w: vm-a", libvirt.ErrDomainAlreadyRunning),
			},
		}

		// Mixed group stop: vm-a already shut off (skip), vm-b races to shut off (skip), vm-c stops normally -> exit 0
		var stopOut bytes.Buffer
		stopCmd := NewRootCmd(Options{
			Out: &stopOut,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		stopCmd.SetArgs([]string{"stop", "mix", "--json"})
		if err := stopCmd.Execute(); err != nil {
			t.Fatalf("stop mix failed: %v", err)
		}
		var stopRep lifecycleReport
		if err := json.Unmarshal(stopOut.Bytes(), &stopRep); err != nil {
			t.Fatalf("invalid stop JSON: %v", err)
		}
		if stopRep.Results[0].Status != "skipped" || stopRep.Results[1].Status != "skipped" || stopRep.Results[2].Status != "ok" {
			t.Fatalf("unexpected mixed stop results: %+v", stopRep.Results)
		}

		// Force stop hitting ErrDomainNotRunning -> skipped, exit 0
		var forceOut bytes.Buffer
		forceCmd := NewRootCmd(Options{
			Out: &forceOut,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		forceCmd.SetArgs([]string{"stop", "--vm", "vm-c", "--force", "--json"})
		if err := forceCmd.Execute(); err != nil {
			t.Fatalf("force stop race failed: %v", err)
		}
		var forceRep lifecycleReport
		if err := json.Unmarshal(forceOut.Bytes(), &forceRep); err != nil {
			t.Fatalf("invalid force stop JSON: %v", err)
		}
		if forceRep.Results[0].Status != "skipped" || forceRep.Results[0].State != libvirt.StateShutOff {
			t.Fatalf("unexpected force stop race result: %+v", forceRep.Results[0])
		}

		// Start hitting ErrDomainAlreadyRunning -> skipped, exit 0
		var startOut bytes.Buffer
		startCmd := NewRootCmd(Options{
			Out: &startOut,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		startCmd.SetArgs([]string{"start", "--vm", "vm-a", "--json"})
		if err := startCmd.Execute(); err != nil {
			t.Fatalf("start race failed: %v", err)
		}
		var startRep lifecycleReport
		if err := json.Unmarshal(startOut.Bytes(), &startRep); err != nil {
			t.Fatalf("invalid start JSON: %v", err)
		}
		if startRep.Results[0].Status != "skipped" || startRep.Results[0].State != libvirt.StateRunning {
			t.Fatalf("unexpected start race result: %+v", startRep.Results[0])
		}
	})

	t.Run("StateShutdown and StatePaused lifecycle handling", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{
			domains: []libvirt.Domain{
				{Name: "vm-shutting", State: libvirt.StateShutdown, Groups: []string{"edge"}},
				{Name: "vm-paused", State: libvirt.StatePaused, Groups: []string{"edge"}},
			},
			shutdownPollsToShutOff: map[string]int{
				"vm-shutting": 2,
			},
		}

		// stop without --wait skips already-shutting-down VM
		var outSkip bytes.Buffer
		cmdSkip := NewRootCmd(Options{
			Out: &outSkip,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmdSkip.SetArgs([]string{"stop", "--vm", "vm-shutting", "--json"})
		if err := cmdSkip.Execute(); err != nil {
			t.Fatalf("stop StateShutdown failed: %v", err)
		}
		if !strings.Contains(outSkip.String(), "already shutting down") {
			t.Fatalf("expected already shutting down message:\n%s", outSkip.String())
		}

		// stop --wait polls StateShutdown until shut off without calling ShutdownDomain again
		fcWait := &fakeClient{
			domains: []libvirt.Domain{
				{Name: "vm-shutting", State: libvirt.StateShutdown, Groups: []string{"edge"}},
			},
			shutdownPollsToShutOff: map[string]int{
				"vm-shutting": 3,
			},
		}
		var outWait bytes.Buffer
		cmdWait := NewRootCmd(Options{
			Out:          &outWait,
			PollInterval: time.Millisecond,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fcWait, nil
			},
		})
		cmdWait.SetArgs([]string{"stop", "--vm", "vm-shutting", "--wait", "--timeout", "100ms", "--json"})
		if err := cmdWait.Execute(); err != nil {
			t.Fatalf("stop --wait StateShutdown failed: %v", err)
		}
		var waitRep lifecycleReport
		if err := json.Unmarshal(outWait.Bytes(), &waitRep); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if waitRep.Results[0].Status != "ok" || waitRep.Results[0].State != libvirt.StateShutOff {
			t.Fatalf("unexpected wait result: %+v", waitRep.Results[0])
		}

		// stop without --force on StatePaused returns helpful error
		var outPausedStop bytes.Buffer
		cmdPausedStop := NewRootCmd(Options{
			Out: &outPausedStop,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmdPausedStop.SetArgs([]string{"stop", "--vm", "vm-paused"})
		if err := cmdPausedStop.Execute(); err == nil || !strings.Contains(outPausedStop.String(), "use --force") {
			t.Fatalf("expected paused hint, got err=%v out=%s", err, outPausedStop.String())
		}

		// start on StatePaused calls ResumeDomain
		var outResume bytes.Buffer
		cmdResume := NewRootCmd(Options{
			Out: &outResume,
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmdResume.SetArgs([]string{"start", "--vm", "vm-paused", "--json"})
		if err := cmdResume.Execute(); err != nil {
			t.Fatalf("start StatePaused failed: %v", err)
		}
		if !strings.Contains(outResume.String(), "resumed from paused") {
			t.Fatalf("expected resumed from paused:\n%s", outResume.String())
		}
	})

	t.Run("conflicting or missing target flags fail before connecting", func(t *testing.T) {
		t.Parallel()
		badArgs := [][]string{
			{"start"},
			{"stop", "lab", "--ungrouped"},
			{"restart", "--group", "lab", "--vm", "debian13"},
			{"status", "debian13", "--vm", "debian13"},
			{"top", "--group", "-invalid"},
		}
		for _, args := range badArgs {
			called := false
			cmd := NewRootCmd(Options{
				ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
					called = true
					return nil, nil
				},
			})
			cmd.SetArgs(args)
			if err := cmd.Execute(); err == nil {
				t.Errorf("expected error for args %v", args)
			}
			if called {
				t.Errorf("ClientFactory should not be called for args %v", args)
			}
		}
	})
}
