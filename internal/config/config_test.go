package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestResolveURI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		flagURI string
		env     map[string]string
		want    string
	}{
		{
			name:    "flag takes highest precedence",
			flagURI: "qemu:///session",
			env: map[string]string{
				"VMLAB_URI":           "qemu:///system?socket=/tmp/a.sock",
				"LIBVIRT_DEFAULT_URI": "qemu:///system?socket=/tmp/b.sock",
			},
			want: "qemu:///session",
		},
		{
			name: "VMLAB_URI overrides LIBVIRT_DEFAULT_URI",
			env: map[string]string{
				"VMLAB_URI":           "qemu:///session",
				"LIBVIRT_DEFAULT_URI": "qemu:///system?socket=/tmp/b.sock",
			},
			want: "qemu:///session",
		},
		{
			name: "LIBVIRT_DEFAULT_URI used when VMLAB_URI unset",
			env: map[string]string{
				"LIBVIRT_DEFAULT_URI": "qemu:///session",
			},
			want: "qemu:///session",
		},
		{
			name: "falls back to DefaultURI",
			env:  map[string]string{},
			want: DefaultURI,
		},
		{
			name:    "whitespace flag falls back to env",
			flagURI: "   ",
			env: map[string]string{
				"VMLAB_URI": "qemu:///session",
			},
			want: "qemu:///session",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ResolveURI(tc.flagURI, func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Fatalf("ResolveURI() = %q, want %q", got, tc.want)
			}
		})
	}
}

func fakeStat(existing ...string) func(string) (os.FileInfo, error) {
	set := make(map[string]struct{}, len(existing))
	for _, p := range existing {
		set[p] = struct{}{}
	}
	return func(path string) (os.FileInfo, error) {
		if _, ok := set[path]; ok {
			return nil, nil
		}
		return nil, errors.New("no such file")
	}
}

func TestResolveLocalSocket(t *testing.T) {
	t.Parallel()

	t.Run("explicit socket query param bypasses stat", func(t *testing.T) {
		t.Parallel()
		got, err := ResolveLocalSocket("qemu:///system?socket=/custom/libvirt.sock", nil, fakeStat())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "/custom/libvirt.sock" {
			t.Fatalf("got %q, want %q", got, "/custom/libvirt.sock")
		}
	})

	t.Run("modular virtqemud socket preferred over monolithic", func(t *testing.T) {
		t.Parallel()
		stat := fakeStat("/run/libvirt/virtqemud-sock", "/run/libvirt/libvirt-sock")
		got, err := ResolveLocalSocket("qemu:///system", nil, stat)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "/run/libvirt/virtqemud-sock" {
			t.Fatalf("got %q, want %q", got, "/run/libvirt/virtqemud-sock")
		}
	})

	t.Run("falls back to monolithic libvirt-sock", func(t *testing.T) {
		t.Parallel()
		stat := fakeStat("/var/run/libvirt/libvirt-sock")
		got, err := ResolveLocalSocket("qemu:///system", nil, stat)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "/var/run/libvirt/libvirt-sock" {
			t.Fatalf("got %q, want %q", got, "/var/run/libvirt/libvirt-sock")
		}
	})

	t.Run("session socket uses XDG_RUNTIME_DIR", func(t *testing.T) {
		t.Parallel()
		getenv := func(k string) string {
			if k == "XDG_RUNTIME_DIR" {
				return "/run/user/1000"
			}
			return ""
		}
		stat := fakeStat("/run/user/1000/libvirt/virtqemud-sock")
		got, err := ResolveLocalSocket("qemu:///session", getenv, stat)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "/run/user/1000/libvirt/virtqemud-sock" {
			t.Fatalf("got %q, want %q", got, "/run/user/1000/libvirt/virtqemud-sock")
		}
	})

	t.Run("missing socket error lists checked paths and systemd hint", func(t *testing.T) {
		t.Parallel()
		_, err := ResolveLocalSocket("qemu:///system", nil, fakeStat())
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		msg := err.Error()
		for _, want := range []string{
			"/run/libvirt/virtqemud-sock",
			"/var/run/libvirt/virtqemud-sock",
			"/run/libvirt/libvirt-sock",
			"/var/run/libvirt/libvirt-sock",
			"virtqemud.socket",
			"libvirtd.socket",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("error %q missing expected substring %q", msg, want)
			}
		}
	})

	t.Run("remote URI returns unsupported error", func(t *testing.T) {
		t.Parallel()
		_, err := ResolveLocalSocket("qemu+ssh://user@host/system", nil, fakeStat())
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !strings.Contains(err.Error(), "not yet supported") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
