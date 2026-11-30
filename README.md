# vmlab

A Go CLI utility for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

## Prerequisites

- Go 1.24+
- `libvirt` (`virtqemud` or `libvirtd`) running locally with permissions for your user (for example, membership in the `libvirt` group)

## Quick Start

```bash
make build    # Build bin/vmlab
make check    # Run formatting, go vet, and tests
```

## Usage

```bash
# List all VMs across qemu:///system
./bin/vmlab ls

# Filter VMs by vmlab group
./bin/vmlab ls --group ncortex

# List VMs not assigned to any group
./bin/vmlab ls --ungrouped

# Assign VMs to a group or remove them
./bin/vmlab group add ncortex ncortex-kali ncortex-win10
./bin/vmlab group rm ncortex ncortex-win10

# List all vmlab groups and their members
./bin/vmlab group ls

# Output structured JSON
./bin/vmlab ls --json

# Override connection URI
./bin/vmlab ls --uri qemu:///session

# Print version
./bin/vmlab version
```

URI resolution follows `--uri` > `VMLAB_URI` > `LIBVIRT_DEFAULT_URI` > `qemu:///system`.

## Documentation

- [Architecture](./docs/ARCHITECTURE.md)
- [Roadmap](./docs/ROADMAP.md)
- [ADR 0001: Initial Architecture](./docs/adr/0001-initial-architecture.md)
