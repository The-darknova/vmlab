# vmlab - Agent Instructions

`vmlab` is a Go CLI utility for grouping and managing KVM/QEMU libvirt virtual machines configured in `virt-manager`, providing single-command group lifecycle control, resource metrics, and connectivity checks.

This file is the **cross-tool source of truth**. Tool-specific bridges (`GEMINI.md`, `CLAUDE.md`) stay thin and must not duplicate rules.

## Repository Map

| Path | Purpose |
| :--- | :--- |
| `cmd/vmlab/` | CLI entrypoint (`main.go`) |
| `docs/` | Architecture docs, ADRs (`docs/adr/`), and `ROADMAP.md` |
| `.agents/` | Project-local agent rules and skills |
| `.no-mistakes.yaml` | Quality, review, lint, and test gate configuration |
| `Makefile` | Unified task runner entrypoints |

## Commands

```bash
make build    # Build the vmlab binary into bin/vmlab
make check    # Run lint and tests
make test     # Run test suite with race detector
make lint     # Run gofmt check and go vet
```

## Conventions

- Toolchain: Go (`go mod`, `gofmt`, `go vet`, `go test -race ./...`). Keep dependencies minimal and idiomatic.
- Keep `docs/` updated when architecture or public interfaces change.
- Record significant architectural decisions as ADRs in `docs/adr/`.
- Never commit secrets or `.env` files; update `.env.example` when adding env vars.
- Use standard hyphens (`-`) or colons (`:`) instead of em-dashes in prose, docs, and commit messages.
