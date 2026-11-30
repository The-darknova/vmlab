# Contributing to vmlab

Thank you for your interest in contributing to `vmlab`. This guide covers local setup, code conventions, testing requirements, and pull request expectations.

## Prerequisites

- **Go 1.24+** (pure Go toolchain; no CGO or `libvirt-devel` C headers required)
- **Hugo Extended 0.170.1** (optional; only needed if you modify `site/`)
- **Local `libvirt` daemon** (`virtqemud` or `libvirtd`) for end-to-end manual verification against `qemu:///system` or `qemu:///session`

## Development Workflow

```bash
# Clone and build bin/vmlab
git clone https://github.com/The-darknova/vmlab.git
cd vmlab
make build

# Run gofmt check, go vet, and full test suite with the race detector
make check

# Individual targets
make lint
make test
```

If you edit documentation or UI under `site/`:

```bash
./scripts/sync-site-release.sh
hugo --gc --minify --source site
```

## Architecture & Coding Conventions

- Keep dependencies minimal, standard-library first, and pure Go (avoid introducing CGO dependencies).
- Follow package boundaries:
  - `cmd/vmlab`: binary entrypoint and dependency wiring
  - `internal/cli`: Cobra commands, input validation, table/JSON rendering
  - `internal/config`: URI resolution and local UNIX socket discovery
  - `internal/libvirt`: `Client` interface and `go-libvirt` RPC implementation
  - `internal/metadata`: XML schema (`https://the-darknova.github.io/vmlab/xmlns/v1`), validation, and normalization
- Update both `docs/` and `site/content/docs/` when CLI behavior, flags, or architecture change.
- Record significant architectural decisions as ADRs in `docs/adr/`.
- Use standard hyphens (`-`) or colons (`:`) rather than em-dashes in prose, documentation, and commit messages.

## Testing Expectations

- Add or update unit tests alongside every code change (`internal/cli`, `internal/config`, `internal/libvirt`, `internal/metadata`).
- Use injected hooks (`getenv`/`stat`) and the fake `libvirt.Client` in tests so `make check` runs deterministically without touching host VMs.
- For manual end-to-end checks against a real libvirt daemon, stay non-destructive on existing user domains and remove any temporary group metadata you added during verification.

## Commit & Pull Request Guidelines

1. Keep pull requests focused on a single feature, bug fix, or documentation update.
2. Write commit messages using Conventional Commits (for example: `feat:`, `fix:`, `docs:`, `ci:`, `style:`, `refactor:`, `test:`).
3. Ensure `make check` and `make build` succeed cleanly before pushing.
4. For user-facing changes, add an entry under `## [Unreleased]` in [CHANGELOG.md](./CHANGELOG.md).

## Reporting Issues & Security

- For bugs or feature proposals, open an issue at [github.com/The-darknova/vmlab/issues](https://github.com/The-darknova/vmlab/issues) with reproduction steps, `vmlab version`, and your libvirt/distro details.
- Do not include secrets, credentials, or sensitive host/network details in issues or pull requests.
