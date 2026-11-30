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
| Mutual exclusion (`vmlab ls`) | Passing both `--group` and `--ungrouped` fails immediately before opening a libvirt connection |
| Group name syntax (`group add`/`rm`) | Enforces `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$` before any domain lookup |
| Pre-flight VM existence (`group add`/`rm`) | Verifies every `<vm>` argument via `GetDomain` prior to writing metadata so partial unknown-VM batches abort cleanly |
