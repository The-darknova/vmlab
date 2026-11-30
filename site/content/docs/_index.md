---
title: "Documentation"
weight: 1
---

`vmlab` is a single-binary Go CLI for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

## Prerequisites

- **Go 1.24+** (for building from source; no CGO or `libvirt-devel` headers required)
- **Libvirt daemon** (`virtqemud` or `libvirtd`) running locally
- **Permissions** to connect to your target libvirt socket (for example, membership in the `libvirt` group for `qemu:///system`, or using `qemu:///session`)

## Build or Download

Prebuilt Linux (`amd64` and `arm64`) release archives are published on [GitHub Releases](https://github.com/The-darknova/vmlab/releases), or you can build from source:

```bash
git clone https://github.com/The-darknova/vmlab.git
cd vmlab
make build
./bin/vmlab version
```

This produces `./bin/vmlab`. To run formatting (`gofmt`), `go vet`, and unit tests with the race detector (`-race`):

```bash
make check
```

## Quick Start

```bash
# 1. List existing libvirt domains
./bin/vmlab ls

# 2. Assign VMs to a group
./bin/vmlab group add ncortex ncortex-kali debian13

# 3. Inspect group status or start/stop/restart VMs (groups, single VMs, or --ungrouped)
./bin/vmlab status ncortex
./bin/vmlab start ncortex
./bin/vmlab stop ncortex --wait

# 4. Monitor live CPU, memory, IPs, and TCP reachability
./bin/vmlab top ncortex

# 5. Open an interactive SSH session using the discovered IP
./bin/vmlab ssh kali@ncortex-kali
```

## Connection URI Precedence

`vmlab` resolves the libvirt connection URI in the following order:

1. `--uri` flag (global flag available on all commands)
2. `VMLAB_URI` environment variable
3. `LIBVIRT_DEFAULT_URI` environment variable
4. `qemu:///system` (default)

Both modular sockets (`virtqemud-sock`) and monolithic sockets (`libvirt-sock`) are discovered automatically across `/run/libvirt`, `/var/run/libvirt`, and `$XDG_RUNTIME_DIR/libvirt` (for `qemu:///session`), along with explicit `?socket=` URI overrides.

## Troubleshooting Socket Permissions

If connecting to `qemu:///system` fails with a permission error on `/run/libvirt/virtqemud-sock`:

- Add your user to the `libvirt` group (and start a new login session):

  ```bash
  sudo usermod -aG libvirt "$USER"
  ```

- Or target your unprivileged user session daemon directly:

  ```bash
  vmlab ls --uri qemu:///session
  ```

## Next Steps

- [CLI Reference](./commands/): Subcommands, flags, validation rules, and JSON schemas
- [Architecture](./architecture/): Package boundaries, RPC connection flow, and XML metadata schema
- [Roadmap](./roadmap/): Completed Phase 1 and Phase 2 milestones
- [Changelog](./changelog/): Tagged releases and unreleased changes on `main`
