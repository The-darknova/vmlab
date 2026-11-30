---
title: "Roadmap"
weight: 4
---

Development of `vmlab` is organized into focused phases, verified with unit tests (`-race`) and live `qemu:///system` integration checks.

## Phase 1: Foundation

| Milestone | Status | Scope |
| :--- | :--- | :--- |
| Repository structure & quality gate | Completed | `Makefile`, `AGENTS.md`, `go vet`, `gofmt`, `go test -race ./...` |
| Core architecture & ADR 0001 | Completed | Package boundaries, XML metadata spec, modular socket discovery |
| Initial CLI vertical slice | Completed | `vmlab ls`, `vmlab version`, `--uri`, `--json`, unit tests |

## Phase 2: Core CLI

| Milestone | Status | Commands & Capabilities |
| :--- | :--- | :--- |
| Libvirt domain metadata grouping | Completed | `vmlab group add`, `vmlab group rm`, `vmlab group ls`, `vmlab ls --ungrouped` |
| Group lifecycle operations | Completed | `vmlab start`, `vmlab stop` (`--force`, `--wait`, `--timeout`), `vmlab restart` (`--force`), `vmlab status` |
| Parallel resource & connectivity probes | Completed | `vmlab top` (`metrics`): concurrent vCPU%, memory stats, IP discovery (`lease`/`agent`/`arp`), and TCP reachability checks |
| Direct SSH convenience command | Completed | `vmlab ssh [user@]<vm>` with IP discovery, `-l`/`-p`/`-i`, `--print-ip`, `--json`, and ssh passthrough |
