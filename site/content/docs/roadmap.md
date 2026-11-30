---
title: "Roadmap"
weight: 4
---

Development of `vmlab` is organized into focused phases, verified with unit tests (`-race`) and live `qemu:///system` integration checks.

## Phase 1: Foundation (Completed)

- Initialize repository structure, agent instructions, and quality gate
- Finalize core architecture and ADR 0001
- Implement initial vertical slice (`vmlab ls`, `vmlab version`, socket discovery, XML metadata parser) and tests

## Phase 2: Core CLI

- **Completed**: Libvirt domain metadata grouping (`vmlab group add`, `vmlab group rm`, `vmlab group ls`, `vmlab ls --ungrouped`)
- **Planned**: Group lifecycle operations (`start`, `stop`, `restart`, `status`)
- **Planned**: Parallel resource metrics and connectivity checks (`top` / `metrics`)
- **Planned**: Direct SSH convenience command (`vmlab ssh <vm>`)
