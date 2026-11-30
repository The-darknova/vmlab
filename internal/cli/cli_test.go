package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"vmlab/internal/libvirt"
)

type fakeClient struct {
	domains []libvirt.Domain
	listErr error
	closed  bool
}

func (f *fakeClient) ListDomains(_ context.Context) ([]libvirt.Domain, error) {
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
	for _, d := range f.domains {
		if d.Name == name {
			d.Groups = slices.Clone(d.Groups)
			return d, nil
		}
	}
	return libvirt.Domain{}, fmt.Errorf("%w: %s", libvirt.ErrDomainNotFound, name)
}

func (f *fakeClient) SetDomainGroups(_ context.Context, name string, groups []string) error {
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

func (f *fakeClient) Close() error {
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
