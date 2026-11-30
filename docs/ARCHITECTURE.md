# vmlab Architecture

`vmlab` is a single-binary Go CLI for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

Online docs are published from [`site/`](../site/) via [`.github/workflows/pages.yml`](../.github/workflows/pages.yml) to [https://the-darknova.github.io/vmlab/](https://the-darknova.github.io/vmlab/).

## Package Layout

| Package | Responsibility |
| :--- | :--- |
| `cmd/vmlab` | Binary entrypoint (`main.go`), build-time `version` variable, wires `libvirt.Connect` into `internal/cli`. |
| `internal/cli` | Cobra root command and subcommands (`ls`, `group add`/`rm`/`ls`, `start`, `stop`, `restart`, `status`, `top`/`metrics`, `ssh`, `version`), `--uri` / `--json` flags, concurrent group lifecycle and metrics runners, table and JSON rendering. |
| `internal/config` | Libvirt URI precedence resolution (`--uri` > `VMLAB_URI` > `LIBVIRT_DEFAULT_URI` > `qemu:///system`) and local UNIX socket discovery. |
| `internal/libvirt` | Domain types (`Domain`, `DomainStats`, `State`), `Client` interface (inventory, telemetry, IP discovery, metadata, and lifecycle actions), and `RPCClient` powered by `github.com/digitalocean/go-libvirt`. |
| `internal/metadata` | XML schema (`https://the-darknova.github.io/vmlab/xmlns/v1`), group name validation, normalization, parsing, and marshaling. |

## Request & Data Flow

1. `cmd/vmlab/main.go` constructs the Cobra root command with a `ClientFactory` wired to `libvirt.Connect`.
2. Subcommands in `internal/cli` validate flags and arguments up front (for example, rejecting `--group` + `--ungrouped`, conflicting positional `[group]` + `--group`, out-of-range `--port`, invalid `--timeout`, or invalid group names via `metadata.ValidateGroupName`).
3. Mutating metadata commands (`group add`, `group rm`) pre-validate every target domain via `client.GetDomain` before writing any metadata changes, leaving unchanged domains untouched.
4. Lifecycle commands (`start`, `stop`, `restart`, `status`) accept a positional `<target>` (auto-detecting group or VM, returning `ErrAmbiguousTarget` if a name matches both) or explicit `--group`, `--vm`, and `--ungrouped` selectors. Domain operations execute across up to 8 concurrent goroutines, map libvirt TOCTOU `ErrOperationInvalid` races to idempotent `skipped` states (`ErrDomainAlreadyRunning` / `ErrDomainNotRunning`), resume paused VMs on `start`, and render complete output before returning any partial-failure error.
5. Resource metrics (`top` / `metrics`) sample cumulative CPU time via `GetDomainStats` concurrently before and after `--interval`, compute memory usage via `DomainMemoryStats`, resolve active IPs via `GetDomainIPs` (DHCP leases, guest agent, ARP), and run parallel TCP reachability checks before rendering table or JSON output.
6. Direct SSH (`ssh [user@]<vm>`) verifies the target VM is running, resolves its primary IP via `GetDomainIPs`, closes the libvirt UNIX socket immediately so nothing holds the hypervisor connection open, and hands off to OpenSSH (`ssh`) or emits JSON/`--print-ip`.
7. `internal/cli` renders aligned tabwriter output by default or indented JSON when `--json` is passed.

## Connection, Socket Discovery, and Authentication

1. `config.ResolveURI` selects the target URI using `--uri`, `VMLAB_URI`, `LIBVIRT_DEFAULT_URI`, or `qemu:///system`.
2. `config.ResolveLocalSocket` inspects an explicit `?socket=` query parameter first, then checks local UNIX socket candidates in order:
   - For `qemu:///system`: `/run/libvirt/virtqemud-sock`, `/var/run/libvirt/virtqemud-sock`, `/run/libvirt/libvirt-sock`, `/var/run/libvirt/libvirt-sock`.
   - For `qemu:///session`: `$XDG_RUNTIME_DIR/libvirt/virtqemud-sock`, `$XDG_RUNTIME_DIR/libvirt/libvirt-sock`.
3. `libvirt.Connect` dials the resolved UNIX socket using `dialers.NewLocal` and calls `ConnectToURI`, which negotiates `AuthList` (supporting `AuthNone` and `AuthPolkit`) before opening the libvirt connection (`ProcConnectOpen`).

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
- `GetDomain` looks up a domain by name and loads its info and groups.
- `SetDomainGroups` checks `DomainIsActive` to choose `DomainAffectConfig` for shut-off domains or `DomainAffectConfig | DomainAffectLive` for active domains (falling back to `DomainAffectLive` for transient domains). When no groups remain on a domain, `SetDomainGroups` deletes the `vmlab` metadata element via `DomainSetMetadata`.

## Testing Strategy

- **Unit tests**: `internal/config`, `internal/metadata`, `internal/libvirt`, and `internal/cli` use pure functions, injected `stat`/`getenv` hooks, and a fake `libvirt.Client` so `make check` runs quickly without mutating host VMs.
- **End-to-end verification**: Run `./bin/vmlab ls` and `./bin/vmlab ls --json` against the host's local `qemu:///system` daemon in read-only mode.
