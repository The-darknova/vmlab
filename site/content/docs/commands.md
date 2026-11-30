---
title: "CLI Reference"
weight: 2
---

## Global Flags

Every command accepts these persistent flags:

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--uri <uri>` | `VMLAB_URI`, `LIBVIRT_DEFAULT_URI`, or `qemu:///system` | Override the libvirt connection URI |
| `--json` | `false` | Emit structured, indented JSON instead of table or text output |
| `-h`, `--help` | - | Show detailed help and examples for any command |

---

## `vmlab ls`

List all libvirt domains with their power state, assigned `vmlab` groups, vCPU count, and memory allocation.

```bash
vmlab ls [flags]
```

### Flags

| Flag | Description |
| :--- | :--- |
| `-g`, `--group <name>` | Filter VMs by group name |
| `--ungrouped` | Show only VMs not assigned to any group |

`--group` and `--ungrouped` are mutually exclusive.

### Examples

```bash
# List all VMs
vmlab ls

# List VMs belonging to a specific group
vmlab ls --group lab

# List VMs not assigned to any group
vmlab ls --ungrouped

# Emit JSON for scripting
vmlab ls --json

# Target a user session libvirt daemon
vmlab --uri qemu:///session ls
```

### JSON Output Schema (`vmlab ls --json`)

```json
[
  {
    "name": "ncortex-kali",
    "uuid": "22222222-2222-2222-2222-222222222222",
    "state": "running",
    "groups": ["ncortex", "pentest"],
    "vcpus": 4,
    "memory_kib": 8388608,
    "max_memory_kib": 8388608
  }
]
```

---

## `vmlab group`

Manage `vmlab` group memberships stored in libvirt domain XML metadata under namespace `https://the-darknova.github.io/vmlab/xmlns/v1`.

- VMs can belong to multiple groups at once.
- Groups exist implicitly while at least one VM belongs to them.
- Group names must be 1-64 characters matching `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`.

### `vmlab group add <group> <vm>...`

Assign one or more libvirt VMs to a group.

- All specified VM names are validated against libvirt before any metadata is written.
- Duplicate VM arguments on the command line are deduplicated in order.
- VMs already in the group are left unchanged (idempotent).
- Works for both running (`DomainAffectConfig | DomainAffectLive`) and shut-off (`DomainAffectConfig`) VMs.

```bash
# Add a single VM
vmlab group add lab debian13

# Add multiple VMs at once
vmlab group add pentest kali metasploitable3

# Machine-readable JSON output
vmlab group add lab debian13 --json
```

```json
{
  "group": "lab",
  "added": ["debian13"],
  "unchanged": []
}
```

### `vmlab group rm <group> <vm>...`

Remove one or more libvirt VMs from a group.

- All specified VM names are validated against libvirt before any metadata is updated.
- VMs not in the group are left unchanged (idempotent).
- Removing a VM's last group cleanly deletes the `vmlab` metadata element from its domain XML.

```bash
# Remove a single VM
vmlab group rm lab debian13

# Remove multiple VMs
vmlab group rm pentest kali metasploitable3

# Machine-readable JSON output
vmlab group rm lab debian13 --json
```

```json
{
  "group": "lab",
  "removed": ["debian13"],
  "unchanged": []
}
```

### `vmlab group ls`

Aggregate all `vmlab` groups across libvirt domains and display total VM count, running VM count, and sorted member names.

```bash
vmlab group ls
vmlab group ls --json
```

```json
[
  {
    "name": "ncortex",
    "count": 2,
    "running": 1,
    "members": ["debian13", "ncortex-kali"]
  }
]
```

---

## Target Selection (`start`, `stop`, `restart`, `status`, `top`)

Lifecycle and telemetry commands accept either an auto-detected positional `[target]` (group name or VM name, including ungrouped VMs) or explicit selector flags:

| Selector | Description |
| :--- | :--- |
| `[target]` | Auto-detect whether `<target>` is a `vmlab` group or a libvirt VM name |
| `-g`, `--group <name>` | Explicitly target all VMs belonging to `<name>` |
| `--vm <name>` | Explicitly target a single VM (including ungrouped VMs) |
| `--ungrouped` | Target all VMs not assigned to any group |

At most one selector can be passed. If a positional `[target]` matches both a group name and a VM name, `vmlab` aborts cleanly with an ambiguity error instructing you to pass `--group` or `--vm`.

---

## `vmlab start [target]`

Boot shut-off virtual machines or resume paused VMs concurrently (up to 8 VMs at a time) for a group, a single VM, or `--ungrouped`.

- Already-running VMs (including concurrent TOCTOU `ErrOperationInvalid` races when active) are reported as `skipped` (`already running`) without error.
- Paused VMs are resumed via `DomainResume` (`resumed from paused`).
- Sibling VMs continue executing if one VM fails; full output is emitted before returning a non-zero exit code on failure.

```bash
vmlab start [target] [flags]
```

### Examples

```bash
# Start all VMs in group lab or a single ungrouped VM
vmlab start lab
vmlab start debian13

# Explicit selectors
vmlab start --group lab
vmlab start --vm debian13
vmlab start --ungrouped

# Machine-readable JSON report
vmlab start lab --json
```

### JSON Output Schema (`vmlab start --json`)

```json
{
  "target": "lab",
  "target_type": "group",
  "group": "lab",
  "action": "start",
  "results": [
    {
      "vm": "debian13",
      "action": "start",
      "status": "ok",
      "state": "running"
    },
    {
      "vm": "ncortex-kali",
      "action": "start",
      "status": "skipped",
      "state": "running",
      "message": "already running"
    }
  ]
}
```

---

## `vmlab stop [target]`

Shut down active virtual machines concurrently for a group, a single VM, or `--ungrouped`.

By default, `vmlab stop` sends an ACPI/guest-agent shutdown signal and returns immediately. Pass `--wait` to poll domain states until every VM reaches `shut off`, or pass `--force` to immediately power off domains via libvirt `DomainDestroy`.

- Shut-off VMs (including VMs that shut down concurrently mid-flight) are skipped idempotently (`already shut off`).
- VMs already in the `shutdown` state are skipped (`already shutting down`), polled when `--wait` is set, or destroyed when `--force` is set.
- Paused VMs require `--force` for power-off (`use --force to power off`).

```bash
vmlab stop [target] [flags]
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-g`, `--group <name>` | - | Target VMs in a group |
| `--vm <name>` | - | Target a specific VM (including ungrouped VMs) |
| `--ungrouped` | `false` | Target all VMs not in any group |
| `-f`, `--force` | `false` | Force immediate power off (`DomainDestroy`) instead of graceful shutdown |
| `-w`, `--wait` | `false` | Poll until every VM reaches the `shut off` state |
| `--timeout <duration>` | `60s` | Maximum time to wait per VM when `--wait` is enabled (must be `> 0`) |

### Examples

```bash
# Send graceful ACPI/guest-agent shutdown to a group or single VM
vmlab stop lab
vmlab stop debian13

# Wait up to 90s for clean shutdown (or all ungrouped VMs)
vmlab stop lab --wait --timeout 90s
vmlab stop --ungrouped --wait

# Force immediate power off
vmlab stop lab --force

# Machine-readable JSON report
vmlab stop lab --json
```

```json
{
  "target": "lab",
  "target_type": "group",
  "group": "lab",
  "action": "force-stop",
  "results": [
    {
      "vm": "debian13",
      "action": "force-stop",
      "status": "skipped",
      "state": "shut off",
      "message": "already shut off"
    },
    {
      "vm": "ncortex-kali",
      "action": "force-stop",
      "status": "ok",
      "state": "shut off"
    }
  ]
}
```

---

## `vmlab restart [target]`

Restart running virtual machines concurrently for a group, a single VM, or `--ungrouped`.

By default, `vmlab restart` requests a graceful guest reboot. Pass `--force` to execute an immediate hardware reset (`DomainReset`). Shut-off VMs are skipped cleanly (`not running`).

```bash
vmlab restart [target] [flags]
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-g`, `--group <name>` | - | Target VMs in a group |
| `--vm <name>` | - | Target a specific VM (including ungrouped VMs) |
| `--ungrouped` | `false` | Target all VMs not in any group |
| `-f`, `--force` | `false` | Force immediate hardware reset (`DomainReset`) instead of graceful reboot |

### Examples

```bash
# Gracefully reboot all active VMs in group lab or a single VM
vmlab restart lab
vmlab restart debian13

# Restart ungrouped VMs or force hardware reset
vmlab restart --ungrouped
vmlab restart lab --force

# Machine-readable JSON report
vmlab restart lab --json
```

---

## `vmlab status [target]`

Display an aggregate power-state summary (`total`, `running`, `shut off`, and `other`) alongside a sorted member table for a group, a single VM, or `--ungrouped`.

```bash
vmlab status [target] [flags]
```

### Examples

```bash
vmlab status lab
vmlab status debian13
vmlab status --ungrouped
vmlab status lab --json
```

```json
{
  "target": "lab",
  "target_type": "group",
  "group": "lab",
  "total": 2,
  "running": 1,
  "shut_off": 1,
  "other": 0,
  "vms": [
    {
      "name": "debian13",
      "uuid": "11111111-1111-1111-1111-111111111111",
      "state": "shut off",
      "groups": ["lab"],
      "vcpus": 2,
      "memory_kib": 0,
      "max_memory_kib": 4194304
    }
  ]
}
```

---

## `vmlab top [target]`

Alias: `vmlab metrics`

Collect live CPU utilization, memory allocation/usage, libvirt-discovered IP addresses, and TCP reachability across all VMs, a specific `vmlab` group, a single VM, or `--ungrouped` in parallel.

- CPU% is measured by sampling cumulative libvirt CPU time before and after `--interval` across all running domains concurrently. Pass `--interval 0` for an immediate snapshot (`cpu_percent: null` / `-`).
- Memory usage reads libvirt `DomainMemoryStats` (`available - unused`, falling back to `rss` or domain allocation) clamped to maximum memory.
- IP addresses are queried across DHCP leases (`lease`), QEMU guest agent (`agent`), and host ARP entries (`arp`), filtered to skip loopback and link-local addresses and sorted with IPv4 first.
- TCP reachability dials `<primary-ip>:<port>` concurrently unless `--no-probe` is passed.

```bash
vmlab top [target] [flags]
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-g`, `--group <name>` | - | Filter VMs by group name |
| `--vm <name>` | - | Target a specific VM (including ungrouped VMs) |
| `--ungrouped` | `false` | Filter to VMs not assigned to any group |
| `--running` | `false` | Only display currently running VMs |
| `--interval <duration>` | `500ms` | CPU sampling window (`0` skips the second sample) |
| `--port <int>` | `22` | TCP port used for connectivity probes (`1..65535`) |
| `--probe-timeout <duration>` | `2s` | Maximum timeout per TCP connectivity probe (must be `> 0`) |
| `--no-probe` | `false` | Skip TCP connectivity checks |

### Examples

```bash
# Inspect all VMs with 500ms CPU sampling and SSH port 22 probe
vmlab top

# Inspect a group or single VM using top or metrics alias
vmlab metrics lab
vmlab top debian13

# Only ungrouped or running VMs, checking HTTP port 80
vmlab top --ungrouped
vmlab top --running --port 80

# Instant memory and IP snapshot without CPU delta or TCP probe
vmlab top --interval 0 --no-probe

# Emit structured JSON metrics
vmlab top lab --json
```

```json
[
  {
    "name": "ncortex-kali",
    "state": "running",
    "groups": ["lab", "pentest"],
    "vcpus": 4,
    "cpu_percent": 12.4,
    "memory_used_kib": 2097152,
    "memory_max_kib": 8388608,
    "memory_percent": 25,
    "ips": ["192.168.122.42"],
    "probe": {
      "port": 22,
      "status": "up",
      "latency_ms": 1.4
    }
  }
]
```

---

## `vmlab ssh [user@]<vm>`

Resolve a running VM's primary IP address via libvirt (DHCP leases, QEMU guest agent, and host ARP) and launch an interactive OpenSSH client session.

- Closes the libvirt UNIX socket before invoking `ssh`.
- Pass additional SSH options or a remote command after `--`.
- Use `--print-ip` or `--json` to inspect the resolved address and SSH command without connecting.

```bash
vmlab ssh [user@]<vm> [-- <ssh-args>...]
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-l`, `--user <name>` | - | SSH login username (mutually exclusive with `user@<vm>`) |
| `-p`, `--port <int>` | `22` | SSH port on the target VM (`1..65535`) |
| `-i`, `--identity <path>` | - | Path to SSH private key identity file |
| `--print-ip` | `false` | Print resolved primary IP and exit without launching `ssh` |

### Examples

```bash
# Open interactive SSH session using discovered primary IP
vmlab ssh ncortex-kali

# Specify user with user@vm or -l/--user
vmlab ssh kali@ncortex-kali
vmlab ssh ncortex-kali -l kali

# Custom port, identity file, and passthrough command
vmlab ssh ncortex-kali -p 2222 -i ~/.ssh/id_lab -- uname -a

# Print primary IP only (useful in scripts)
vmlab ssh ncortex-kali --print-ip

# Emit JSON target summary and command
vmlab ssh kali@ncortex-kali --json
```

```json
{
  "vm": "ncortex-kali",
  "ip": "192.168.122.42",
  "ips": ["192.168.122.42", "fd00::42"],
  "user": "kali",
  "port": 22,
  "command": ["ssh", "kali@192.168.122.42"]
}
```

---

## `vmlab version`

Print the `vmlab` build version in plain text or as a JSON object (`--json`).

```bash
vmlab version
vmlab version --json
```

```json
{
  "version": "dev"
}
```

---

## Validation & Error Handling

| Check | Behavior |
| :--- | :--- |
| Mutual exclusion (`ls`, `start`, `stop`, `restart`, `status`, `top`, `ssh`) | Rejects conflicting target selectors (`--group` + `--ungrouped`, positional `<target>` + `--group`/`--vm`/`--ungrouped`, or `user@vm` + `--user`) before opening a libvirt connection |
| Ambiguous positional target (`start`/`stop`/`restart`/`status`/`top`) | Aborts with `ambiguous target` if `[target]` matches both a group name and a VM name, prompting `--group` or `--vm` |
| Group name syntax (`group add`/`rm`, `--group`) | Enforces `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$` before any domain lookup |
| Flag bounds (`stop`, `top`, `ssh`) | Rejects `--timeout <= 0`, `--interval < 0`, `--port` outside `1..65535`, and `--probe-timeout <= 0` up front |
| Empty or unknown target (`start`/`stop`/`restart`/`status`/`top`) | Returns `group not found` (`--group`), `domain not found` (`--vm`), or `target not found` (positional/`--ungrouped`) |
| Non-running VM or missing IP (`vmlab ssh`) | Fails clearly when the target VM is not running or has no discovered IP address |
| Partial lifecycle failure | Completes all sibling VM actions, prints full table or JSON report, and exits non-zero summarizing failure count |
| Pre-flight VM existence (`group add`/`rm`) | Verifies every `<vm>` argument via `GetDomain` prior to writing metadata so partial unknown-VM batches abort cleanly |
