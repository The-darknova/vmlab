# vmlab

A single-binary Go CLI utility for grouping and managing KVM/QEMU libvirt virtual machines created and configured in `virt-manager`.

- **Documentation Site**: [https://the-darknova.github.io/vmlab/](https://the-darknova.github.io/vmlab/)
- **CLI Reference**: [https://the-darknova.github.io/vmlab/docs/commands/](https://the-darknova.github.io/vmlab/docs/commands/)

## Highlights

- **Pure-Go Libvirt RPC**: Built on `github.com/digitalocean/go-libvirt` with zero CGO dependencies and no `virsh` output scraping.
- **Native Domain XML Metadata**: Stores group memberships directly inside each VM's `<metadata>` block under `https://the-darknova.github.io/vmlab/xmlns/v1`, staying in sync across renames and edits in `virt-manager`.
- **Modular & Monolithic Socket Discovery**: Automatically resolves both `virtqemud-sock` and `libvirt-sock` endpoints with Polkit authentication.
- **Machine-Readable JSON**: Pass `--json` on any command for clean scripting alongside aligned table output.

## Prerequisites

- Go 1.24+ (for building from source)
- `libvirt` (`virtqemud` or `libvirtd`) running locally with permissions for your user (for example, membership in the `libvirt` group, or `qemu:///session`)

## Quick Start

```bash
make build    # Build bin/vmlab
make check    # Run formatting, go vet, and tests with -race
make test     # Run go test -race ./...
make lint     # Run gofmt check and go vet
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

# Manage lifecycle across a group, an individual/ungrouped VM, or all ungrouped VMs
./bin/vmlab status ncortex
./bin/vmlab start ncortex
./bin/vmlab restart ncortex
./bin/vmlab stop ncortex --wait --timeout 90s
./bin/vmlab start debian13
./bin/vmlab stop --ungrouped

# Monitor CPU, memory, IPs, and TCP reachability in parallel
./bin/vmlab top
./bin/vmlab top ncortex --port 22
./bin/vmlab top --ungrouped

# Open an interactive SSH session via discovered VM IP
./bin/vmlab ssh kali@ncortex-kali
./bin/vmlab ssh ncortex-kali --print-ip

# Output structured JSON
./bin/vmlab ls --json

# Override connection URI
./bin/vmlab ls --uri qemu:///session

# Print version
./bin/vmlab version
```

URI resolution follows `--uri` > `VMLAB_URI` > `LIBVIRT_DEFAULT_URI` > `qemu:///system`.

## Documentation

- [Online Documentation (GitHub Pages)](https://the-darknova.github.io/vmlab/)
- [Architecture](./docs/ARCHITECTURE.md)
- [Roadmap](./docs/ROADMAP.md)
- [ADR 0001: Initial Architecture](./docs/adr/0001-initial-architecture.md)

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](./CONTRIBUTING.md) before opening a pull request.

## License

Licensed under the [MIT License](./LICENSE).
