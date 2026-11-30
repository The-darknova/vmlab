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
	shutdownErr            map[string]error
	destroyErr             map[string]error
	rebootErr              map[string]error
	resetErr               map[string]error
	shutdownPollsToShutOff map[string]int
	getCounts              map[string]int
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

	t.Run("nonexistent group returns ErrGroupNotFound", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"start", "missing"})

		err := cmd.Execute()
		if !errors.Is(err, ErrGroupNotFound) {
			t.Fatalf("got err %v, want ErrGroupNotFound", err)
		}
		if !fc.closed {
			t.Error("expected client.Close() to be called on group lookup error")
		}
	})

	t.Run("invalid group name fails before connecting", func(t *testing.T) {
		t.Parallel()
		called := false
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				called = true
				return nil, nil
			},
		})
		cmd.SetArgs([]string{"start", "-bad"})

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

	t.Run("nonexistent group returns ErrGroupNotFound", func(t *testing.T) {
		t.Parallel()
		fc := &fakeClient{domains: groupSampleDomains()}
		cmd := NewRootCmd(Options{
			ClientFactory: func(_ context.Context, _ string) (libvirt.Client, error) {
				return fc, nil
			},
		})
		cmd.SetArgs([]string{"status", "empty"})

		err := cmd.Execute()
		if !errors.Is(err, ErrGroupNotFound) {
			t.Fatalf("got err %v, want ErrGroupNotFound", err)
		}
	})
}
