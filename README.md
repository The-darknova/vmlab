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
