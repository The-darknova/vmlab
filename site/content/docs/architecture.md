---
title: "Architecture"
weight: 3
---

`vmlab` is designed around a small, modular package boundary with zero CGO dependencies and zero external state files.

## Package Layout

| Package | Responsibility |
| :--- | :--- |
| `cmd/vmlab` | Binary entrypoint (`main.go`), build-time `version` variable, wires `libvirt.Connect` into `internal/cli`. |
| `internal/cli` | Cobra root command and subcommands (`ls`, `group add`/`rm`/`ls`, `start`, `stop`, `restart`, `status`, `top`/`metrics`, `ssh`, `version`), `--uri` / `--json` flags, concurrent group lifecycle and metrics runners, table and JSON rendering. |
| `internal/config` | Libvirt URI precedence resolution (`--uri` > `VMLAB_URI` > `LIBVIRT_DEFAULT_URI` > `qemu:///system`) and local UNIX socket discovery. |
| `internal/libvirt` | Domain types (`Domain`, `DomainStats`, `State`), `Client` interface (inventory, telemetry, IP discovery, metadata, and lifecycle actions), and `RPCClient` powered by `github.com/digitalocean/go-libvirt`. |
| `internal/metadata` | XML schema (`https://the-darknova.github.io/vmlab/xmlns/v1`), group name validation, normalization, parsing, and marshaling. |

## Request & Data Flow

1. `cmd/vmlab/main.go` creates the root Cobra command and injects a `ClientFactory` calling `libvirt.Connect`.
2. Subcommands in `internal/cli` validate flags (`--group` + `--ungrouped`, `--port`, `--interval`, `--timeout`) and group names up front before dialing libvirt.
3. Mutating metadata commands (`group add`, `group rm`) inspect every target domain via `GetDomain` prior to calling `SetDomainGroups`, skipping untouched domains.
4. Lifecycle commands (`start`, `stop`, `restart`, `status`) accept a positional `<target>` (auto-detecting group or VM, returning `ErrAmbiguousTarget` on collisions) or explicit `--group`, `--vm`, and `--ungrouped` selectors. Operations run across up to 8 concurrent goroutines, handle TOCTOU `ErrOperationInvalid` state races idempotently (`ErrDomainAlreadyRunning` / `ErrDomainNotRunning`), resume paused VMs on `start`, and render full output before returning any partial-failure error.
5. Telemetry and connectivity checks (`top` / `metrics`) sample domain CPU and memory stats via `GetDomainStats` concurrently around `--interval`, query IPs across lease/agent/ARP sources via `GetDomainIPs`, and run parallel TCP probes on `--port`.
6. Direct SSH (`ssh [user@]<vm>`) verifies the domain is running, resolves its primary IP via `GetDomainIPs`, closes the libvirt socket cleanly, and spawns `ssh` (or emits `--print-ip` / `--json`).
7. Outputs render as aligned tables via `text/tabwriter` or indented JSON when `--json` is passed.

## Connection, Socket Discovery, and Authentication

1. `config.ResolveURI` selects the target URI using `--uri`, `VMLAB_URI`, `LIBVIRT_DEFAULT_URI`, or `qemu:///system`.
2. `config.ResolveLocalSocket` inspects an explicit `?socket=` query parameter first, then checks local UNIX socket candidates in order:
   - For `qemu:///system`: `/run/libvirt/virtqemud-sock`, `/var/run/libvirt/virtqemud-sock`, `/run/libvirt/libvirt-sock`, `/var/run/libvirt/libvirt-sock`.
   - For `qemu:///session`: `$XDG_RUNTIME_DIR/libvirt/virtqemud-sock`, `$XDG_RUNTIME_DIR/libvirt/libvirt-sock`.
3. `libvirt.Connect` dials the resolved UNIX socket using `dialers.NewLocal` and calls `ConnectToURI`, negotiating `AuthList` (`AuthNone` and `AuthPolkit`) before opening the libvirt connection (`ProcConnectOpen`).

## Domain Group Metadata Format

Group membership is stored inside each libvirt domain's native `<metadata>` block under namespace `https://the-darknova.github.io/vmlab/xmlns/v1`:

```xml
<meta xmlns="https://the-darknova.github.io/vmlab/xmlns/v1">
  <groups>
    <group>alpha</group>
    <group>beta</group>
  </groups>
</meta>
```

- Group names must match `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`.
- Groups are trimmed, deduplicated, and sorted lexicographically on parse and marshal.
- When a domain has no `vmlab` metadata yet, libvirt returns `VIR_ERR_NO_DOMAIN_METADATA` (code 80), which `RPCClient` maps to an empty slice (`[]string{}`).
- `SetDomainGroups` checks `DomainIsActive` to choose `DomainAffectConfig` for shut-off domains or `DomainAffectConfig | DomainAffectLive` for active domains (falling back to `DomainAffectLive` for transient domains). When no groups remain on a domain, `SetDomainGroups` removes the `vmlab` metadata element via `DomainSetMetadata`.

## Testing Strategy

- **Unit tests**: `internal/config`, `internal/metadata`, `internal/libvirt`, and `internal/cli` use pure functions, injected `stat`/`getenv` hooks, and a fake `libvirt.Client` so `make check` runs quickly without mutating host VMs.
- **End-to-end verification**: Run `./bin/vmlab ls` and `./bin/vmlab ls --json` against a local `qemu:///system` daemon in read-only mode, plus full round-trip metadata checks on a dedicated test domain.

## ADR 0001 Summary

Key decisions recorded in `docs/adr/0001-initial-architecture.md`:

- **Single static Go binary**: Enables fast startup and goroutine-based concurrency for parallel VM telemetry and reachability checks.
- **Pure-Go RPC via `go-libvirt`**: Avoids C toolchain dependencies while keeping full fidelity with libvirt daemons.
- **Native domain `<metadata>` storage**: Prevents state drift when VMs are renamed, edited, or deleted in `virt-manager` or `virsh`.
- **Modular daemon first-class support**: Works out of the box on Arch Linux, modern Fedora, and Debian/Ubuntu setups.
