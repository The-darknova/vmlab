# vmlab

A Go CLI utility for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

## Prerequisites

- Go 1.24+
- `libvirt` / `virsh` (for managing KVM/QEMU domains)

## Quick Start

```bash
make build    # Build bin/vmlab
make check    # Run formatting, go vet, and tests
```

## Documentation

- [Roadmap](./docs/ROADMAP.md)
- [ADR 0001: Initial Architecture](./docs/adr/0001-initial-architecture.md)
