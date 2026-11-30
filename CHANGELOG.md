# Changelog

All notable changes to `vmlab` are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases adhere to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Domain inventory commands: `vmlab ls`, `vmlab ls --group <name>`, `vmlab ls --ungrouped`, and `vmlab version` with aligned table and `--json` output.
- Group management commands: `vmlab group add <group> <vm>...`, `vmlab group rm <group> <vm>...`, and `vmlab group ls`.
- Group lifecycle commands: `vmlab start <group>`, `vmlab stop <group>` (`--force`, `--wait`, `--timeout`), `vmlab restart <group>` (`--force`), and `vmlab status <group>` with bounded concurrent execution and `--json` reporting.
- Parallel telemetry and reachability command: `vmlab top [group]` (alias `vmlab metrics`) with concurrent CPU% sampling, libvirt memory stats, multi-source IP discovery (DHCP leases, guest agent, ARP), and TCP port probes.
- Direct SSH command: `vmlab ssh [user@]<vm>` resolving live VM IPs from libvirt (`lease`, `agent`, `arp`), supporting `-l`/`--user`, `-p`/`--port`, `-i`/`--identity`, `--print-ip`, `--json`, and `-- <ssh-args>...` passthrough.
- Pure-Go libvirt RPC client (`github.com/digitalocean/go-libvirt`) with modular (`virtqemud-sock`) and monolithic (`libvirt-sock`) UNIX socket discovery and Polkit authentication.
- Native libvirt domain `<metadata>` XML grouping under namespace `https://the-darknova.github.io/vmlab/xmlns/v1`.
- Online documentation site powered by Hugo + Hextra and deployed via GitHub Actions to GitHub Pages.
- Automated tag-triggered release workflow (`v*`) building static Linux `amd64` and `arm64` release archives.

### Changed
- Expanded Cobra CLI help output with grouped commands, workflow examples, and bottom-aligned connection URI precedence.
- Extended `start`, `stop`, `restart`, `status`, and `top` (`metrics`) to support individual/ungrouped VMs via positional `<target>` auto-detection or `--group`, `--vm`, and `--ungrouped` flags, with TOCTOU race-safe idempotent skipping and paused-VM handling.
