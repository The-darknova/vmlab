---
title: "Changelog"
weight: 5
---

## Published Releases

{{< github-releases >}}

---

All notable changes to `vmlab` are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases adhere to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v0.1.0] - 2026-11-30

### Added
- Domain inventory commands: `vmlab ls`, `vmlab ls --group <name>`, `vmlab ls --ungrouped`, and `vmlab version` with aligned table and `--json` output.
- Group management commands: `vmlab group add <group> <vm>...`, `vmlab group rm <group> <vm>...`, and `vmlab group ls`.
- Concurrent lifecycle commands: `vmlab start [target]`, `vmlab stop [target]` (`--force`, `--wait`, `--timeout`), `vmlab restart [target]` (`--force`), and `vmlab status [target]` supporting groups, individual/ungrouped VMs, and `--ungrouped`.
- Parallel telemetry and reachability command: `vmlab top [target]` (alias `vmlab metrics`) with concurrent CPU% sampling, libvirt memory stats, multi-source IP discovery (DHCP leases, guest agent, ARP), and TCP port probes.
- Direct SSH command: `vmlab ssh [user@]<vm>` resolving live VM IPs from libvirt, supporting `-l`/`--user`, `-p`/`--port`, `-i`/`--identity`, `--print-ip`, `--json`, and `-- <ssh-args>...` passthrough.
- Pure-Go libvirt RPC client (`github.com/digitalocean/go-libvirt`) with modular (`virtqemud-sock`) and monolithic (`libvirt-sock`) UNIX socket discovery, Polkit authentication, and TOCTOU-safe lifecycle error mapping.
- Native libvirt domain `<metadata>` XML grouping under namespace `https://the-darknova.github.io/vmlab/xmlns/v1`.
- Online documentation site powered by Hugo + Hextra and automated GitHub Actions workflows for GitHub Pages and static Linux `amd64`/`arm64` releases.
