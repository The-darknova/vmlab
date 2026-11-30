package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DefaultURI is the default libvirt connection URI, matching virt-manager defaults.
const DefaultURI = "qemu:///system"

// ResolveURI returns the effective libvirt connection URI using precedence:
// flagURI > VMLAB_URI > LIBVIRT_DEFAULT_URI > DefaultURI.
func ResolveURI(flagURI string, getenv func(string) string) string {
	if v := strings.TrimSpace(flagURI); v != "" {
		return v
	}
	if getenv != nil {
		if v := strings.TrimSpace(getenv("VMLAB_URI")); v != "" {
			return v
		}
		if v := strings.TrimSpace(getenv("LIBVIRT_DEFAULT_URI")); v != "" {
			return v
		}
	}
	return DefaultURI
}

// ResolveLocalSocket resolves the local UNIX domain socket path for a libvirt URI.
func ResolveLocalSocket(uri string, getenv func(string) string, stat func(string) (os.FileInfo, error)) (string, error) {
	if strings.TrimSpace(uri) == "" {
		uri = DefaultURI
	}
	if stat == nil {
		stat = os.Stat
	}

	parsed, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("invalid libvirt URI %q: %w", uri, err)
	}

	if sock := strings.TrimSpace(parsed.Query().Get("socket")); sock != "" {
		return sock, nil
	}

	if parsed.Host != "" || strings.Contains(parsed.Scheme, "+") {
		return "", fmt.Errorf("remote libvirt URI %q is not yet supported for direct local socket connections", uri)
	}

	if parsed.Scheme != "qemu" {
		return "", fmt.Errorf("unsupported libvirt URI scheme %q in %q (only local qemu:///system and qemu:///session are supported)", parsed.Scheme, uri)
	}

	var candidates []string
	switch parsed.Path {
	case "/system":
		candidates = []string{
			"/run/libvirt/virtqemud-sock",
			"/var/run/libvirt/virtqemud-sock",
			"/run/libvirt/libvirt-sock",
			"/var/run/libvirt/libvirt-sock",
		}
	case "/session":
		var runtimeDir string
		if getenv != nil {
			runtimeDir = strings.TrimSpace(getenv("XDG_RUNTIME_DIR"))
		}
		if runtimeDir == "" {
			return "", fmt.Errorf("cannot resolve qemu:///session socket: XDG_RUNTIME_DIR is not set (pass ?socket=/path/to/sock to override)")
		}
		candidates = []string{
			filepath.Join(runtimeDir, "libvirt", "virtqemud-sock"),
			filepath.Join(runtimeDir, "libvirt", "libvirt-sock"),
		}
	default:
		return "", fmt.Errorf("unsupported local qemu URI path %q in %q (expected /system or /session)", parsed.Path, uri)
	}

	for _, candidate := range candidates {
		if _, err := stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("no libvirt socket found for %q (checked: %s); check that virtqemud.socket or libvirtd.socket is running", uri, strings.Join(candidates, ", "))
}
