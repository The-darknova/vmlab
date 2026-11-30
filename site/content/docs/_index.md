---
title: "Documentation"
weight: 1
---

`vmlab` is a single-binary Go CLI for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

## Prerequisites

- **Go 1.24+** (for building from source; no CGO or `libvirt-devel` headers required)
- **Libvirt daemon** (`virtqemud` or `libvirtd`) running locally
- **Permissions** to connect to your target libvirt socket (for example, membership in the `libvirt` group for `qemu:///system`, or using `qemu:///session`)

## Build from Source

```bash
git clone https://github.com/The-darknova/vmlab.git
cd vmlab
make build
```

This produces `./bin/vmlab`. To run formatting, `go vet`, and unit tests with the race detector:

```bash
make check
```

## Quick Start

```bash
# 1. List existing libvirt domains
./bin/vmlab ls

# 2. Assign VMs to a group
./bin/vmlab group add ncortex ncortex-kali debian13

# 3. Filter VMs by group or inspect ungrouped VMs
./bin/vmlab ls --group ncortex
./bin/vmlab ls --ungrouped

# 4. Summarize all groups
./bin/vmlab group ls
```

## Connection URI Precedence

`vmlab` resolves the libvirt connection URI in the following order:

1. `--uri` flag (global flag available on all commands)
2. `VMLAB_URI` environment variable
3. `LIBVIRT_DEFAULT_URI` environment variable
4. `qemu:///system` (default)

Both modular sockets (`virtqemud-sock`) and monolithic sockets (`libvirt-sock`) are discovered automatically across `/run/libvirt`, `/var/run/libvirt`, and `$XDG_RUNTIME_DIR/libvirt` (for `qemu:///session`), along with explicit `?socket=` URI overrides.
