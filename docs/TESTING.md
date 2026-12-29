# Testing

Use an isolated checkout with Go 1.26 or later, a toolchain that supports the
Go race detector, Make, Python 3 and golangci-lint v2. Run from the CLI root.

~~~sh
make check
make docs-links
make coverage-check
~~~

The first target builds `build/ebm`, runs race tests, lint and vet. The link
checker resolves local Markdown paths. The coverage gate starts a separate
uncached run. It requires at least 95% of statements in each Go package,
including `cmd/ebm`. It compares raw counts and rejects missing profiles.
A rounded percentage or an overall average can hide a failing package.

The release configuration disables Go workspace overrides. Test that setup
first. If you also work on the library, repeat with your local workspace and
verify which module version supplied the writer. Keep workspace files local.

## File safety

Use generated books in disposable directories. The five small books under
`internal/operations/testdata` came from the library fixture generators.
Ordinary CLI tests need no adjacent library checkout. The optional repair
fixture script reads the sibling project's generated test data.

On macOS use a volume with cloning and atomic exchange support. Exercise valid
inputs, successful replacements, failed backups, stale edits, recovery and
quarantine approval. Verify the original bytes, retained snapshots, report paths
and nonzero exits on failure. Other platforms must refuse in-place repair.
Check interactive screens with headless event tests and repeat cancellation
under the race detector. Never run repair tests on a personal collection.

See [automation](CI.md) for branch checks and the additional release publishing stage.
