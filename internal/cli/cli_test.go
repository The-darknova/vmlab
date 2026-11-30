package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	return f.domains, nil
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
