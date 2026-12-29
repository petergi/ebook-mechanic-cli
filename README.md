# ebook-mechanic-cli

Use **ebm** to check EPUB and PDF files, review issues and repair supported problems.
Validation leaves books in place. A failed operation never requests automatic deletion,
cleanup or a move to an invalid folder. The Calibre screen is read-only.

## Build and try it

Use Go 1.26 or later. From the project root, build the CLI and check the included
small EPUB. These examples use the local binary.

~~~sh
make build
./build/ebm --version
./build/ebm validate internal/operations/testdata/minimal.epub
./build/ebm --help
~~~

The `--version` flag prints the CLI module version embedded by Go. A local
build may report a development version or a version based on a Git revision.
Include this output when reporting an issue.

Starting the binary without arguments opens the interactive menu. Passing a book
or directory directly runs validation. The [command guide](docs/CLI_REFERENCE.md)
covers batch selection, standard input, output and automation. See the
[interactive guide](docs/USER_GUIDE.md) for keyboard controls.

## Before repairing

- The pinned ebook-mechanic-lib v0.4.2 includes checked repair output.
  In-place repair requires a macOS volume supporting cloning and atomic
  name exchange. Other platforms support validation and reporting.
- Use an unmanaged copy with no other writers. Close readers and editors.
  Links, ambiguous paths, managed Calibre collections and inaccessible backups
  block repair. Aggressive repair can discard content even if validation passes.
- For each book that reaches backup creation, repair makes a private directory under
  .ebm/backups in its parent or a specified same-volume backup base.
  Failed attempts can retain snapshots and candidates. Keep those files until
  review. Read [repair and recovery](docs/adr/0008-verified-repair.md) before
  restoring a book or retrying an interrupted operation. On macOS, the
  recovery command can check the recorded state and copy the verified
  original to a new file without replacing the live book.

## Upgrading scripts

Use the executable name **ebm**. Remove the old backup bypass, validation bypass,
automatic removal, failed-book move and directory cleanup flags. They are rejected.
Use a new report path with a supported extension. A report never replaces a book
or an existing report. Exit status 1 covers invalid books, incomplete processing
and report failures. A batch can contain both completed repairs and untouched books.

On macOS the separate quarantine command can preview one explicitly unmanaged
metadata folder. It requires typed approval to move or restore it. The command
guide describes the restrictions. There is no automatic cleanup step.

## Development

[Architecture](docs/ARCHITECTURE.md) · [Tests](docs/TESTING.md) ·
[Automation](docs/CI.md) · [Decisions](docs/ADR_INDEX.md) ·
[Outcomes](docs/ERROR_CODES.md) · [Validation scope](docs/SPECS.md)
