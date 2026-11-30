# ADR 0001: Initial Architecture

- **Status**: Accepted
- **Date**: 2026-11-29

## Context
Lab workflows often require provisioning and configuring multiple dedicated KVM/QEMU VMs in `virt-manager`, while `virt-manager` itself lacks native VM grouping. Operating on a lab requires a lightweight CLI that feels like `minikube` in the terminal: listing VMs by group, powering an entire group on or off with a single command, and checking resource usage and network connectivity across the group.

## Decision
- **Language & Distribution**: Build `vmlab` in Go as a single static binary under `cmd/vmlab/`, giving fast startup and built-in concurrency for parallel status, metrics, and connectivity checks across all VMs in a lab group.
- **Libvirt RPC Client**: Use `github.com/digitalocean/go-libvirt` as a pure-Go libvirt RPC client (no CGO or `libvirt-devel` C header dependency, and no shelling out to `virsh` for core inventory/lifecycle calls). Default to `qemu:///system` (matching `virt-manager`), with URI resolution precedence `--uri` > `VMLAB_URI` > `LIBVIRT_DEFAULT_URI` > `qemu:///system`.
- **Modular Daemon Socket Discovery & Auth**: Support both modular (`virtqemud-sock`) and monolithic (`libvirt-sock`) UNIX domain sockets under `/run/libvirt` and `/var/run/libvirt` (or `$XDG_RUNTIME_DIR/libvirt` for `qemu:///session`, plus explicit `?socket=` overrides). Perform the libvirt `AuthList` / `AuthPolkit` handshake on connection via `ConnectToURI`.
- **CLI Framework**: Use `github.com/spf13/cobra` under `internal/cli` with dependency-injected `ClientFactory` and output writers so all commands support clean unit testing and `--json` / table output modes.
- **Group Membership Storage**: Store VM group assignments in native libvirt domain `<metadata>` XML under namespace `https://the-darknova.github.io/vmlab/xmlns/v1` (prefix `vmlab`) supporting multiple `<group>` entries per domain:
  ```xml
  <meta xmlns="https://the-darknova.github.io/vmlab/xmlns/v1">
    <groups>
      <group>ncortex</group>
    </groups>
  </meta>
  ```
  Tags remain attached to the domain across renames or edits in `virt-manager` without external state drift.
- **Package Layout**: Organize the codebase into `cmd/vmlab` (entrypoint), `internal/cli` (Cobra commands and formatting), `internal/config` (URI and socket resolution), `internal/libvirt` (client interface and `go-libvirt` RPC implementation), and `internal/metadata` (XML schema, validation, and group manipulation).
- **Optional Local Policy Config**: Reserve `~/.config/vmlab/` for optional group-level policies (such as boot ordering, startup delays, or default SSH users) that do not belong on individual VM domains.
- **Parallel Probing**: Query domain stats, IP addresses (`domifaddr` / guest agent / ARP fallback), and reachability checks (ICMP/TCP) concurrently per group.

## Consequences
- No external database, daemon, or CGO toolchain is required; `libvirtd` / `virtqemud` remains the single source of truth for VM inventory and group tags.
- Modular libvirt deployments (such as Arch Linux and modern Fedora) work out of the box alongside monolithic `libvirtd` hosts.
- VMs on bridged networks without `qemu-guest-agent` may require an ARP table fallback for IP discovery.
- Adding or modifying group metadata requires write access to the target `libvirt` connection URI.
