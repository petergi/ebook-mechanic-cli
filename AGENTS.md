# Repository Guidelines

## Project Overview

ebook-mechanic-cli is a CLI tool for ebook processing and management, written in Go.

## Project Structure & Module Organization

- `cmd/ebm/` holds the CLI entrypoint.
- `internal/operations/` contains validation/repair/batch orchestration.
- `internal/tui/` contains the Bubble Tea app coordinator, models, and styles.
- `docs/` contains architecture and ADRs.
- Build artifacts go to `build/` and `dist/`.
- The completion command prints scripts to standard output.
- Small generated fixtures are tracked under `internal/operations/testdata/`.
  The optional repair fixture helper uses `test-library/` by default.

## Build, Test, and Development Commands

- Build the local binary with `make build`. The executable is `build/ebm`.
- Check the standalone module and the optional local library workspace separately.
- Run `make check` and `make docs-links`.
- Run `make coverage-check` to enforce the per-package release requirement.
- Exercise file changes only on generated books in temporary directories.
- Have a documentation specialist check changes against the current source,
  command help, workflows and tests. Update every affected guide and example in
  the same stage. Mark superseded decisions and preserve their historical context.
  Run documented commands in an isolated copy and verify local links.

## Coding Style & Naming Conventions

- Format with `gofmt`.
- Keep comments minimal and only for complex logic.
- Prefer small, focused packages aligned to operations vs. TUI boundaries.

## Testing Guidelines

- Use `go test ./...` for full runs.
- Keep unit tests fast; avoid slow filesystem/network dependencies.
- Name tests with Go conventions: `TestXxx`, `BenchmarkXxx`.

## Commit & Pull Request Guidelines

- Use Conventional Commits (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`, `perf:`, `ci:`).
- Keep PRs scoped and include a short summary plus how you tested.

## Code Organization

- Use a standard CLI framework (cobra, urfave/cli, or similar) for command structure.
- Organize commands in separate packages under `cmd/`.
- Place business logic in dedicated packages separate from CLI handling.
- Implement concurrent file processing using goroutines and worker pools for performance.
- Return errors up the call stack; handle at appropriate levels with context.

## Architecture Overview

- TUI uses Bubble Tea for state management and views.
- Operations layer orchestrates validation/repair via the library.

## Development Notes

- `.gitignore` excludes IDE-specific directories (`.vscode/`, `.idea/`, `.cursor/`, etc.).
- Temporary files and debug artifacts are excluded from version control.
- Keep generated reports out of source control. Only selected paths are ignored.
