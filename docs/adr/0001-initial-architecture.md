# ADR 0001: Initial Architecture

- **Status**: Proposed
- **Date**: 2026-11-29

## Context
Lab workflows often require provisioning and configuring multiple dedicated KVM/QEMU VMs in `virt-manager`, while `virt-manager` itself lacks native VM grouping. Operating on a lab requires a lightweight CLI that feels like `minikube` in the terminal: listing VMs by group, powering an entire group on or off with a single command, and checking resource usage and network connectivity across the group.

## Decision
- **Language & Distribution**: Build `vmlab` in Go as a single static binary under `cmd/vmlab/`, giving fast startup and built-in concurrency for parallel status, metrics, and connectivity checks across all VMs in a lab group.
- **Libvirt Integration**: Target `libvirt` with `qemu:///system` as the default connection URI (matching `virt-manager` defaults, while allowing overrides via flag or environment variable).
- **Group Membership Storage**: Store VM group assignments in native libvirt domain `<metadata>` XML so tags stay attached to the domain across renames or deletions inside `virt-manager` without state drift.
- **Optional Local Policy Config**: Reserve `~/.config/vmlab/` for optional group-level policies (such as boot ordering, startup delays, or default SSH users) that do not belong on individual VM domains.
- **Parallel Probing**: Query domain stats, IP addresses (`domifaddr` / guest agent / ARP fallback), and reachability checks (ICMP/TCP) concurrently per group.

## Consequences
- No external database or daemon is required; `libvirtd` remains the source of truth for VM inventory and group tags.
- VMs on bridged networks without `qemu-guest-agent` may require an ARP table fallback for IP discovery.
- Adding or modifying group metadata requires write access to the target `libvirt` connection URI.
