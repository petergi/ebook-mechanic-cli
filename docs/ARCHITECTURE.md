# Architecture

`cmd/ebm/main.go` starts the Bubble Tea terminal menu when there are no
arguments. With arguments, Cobra handles commands and a single shorthand path.
Both interfaces call `internal/operations`. The executable owns process exits.

| Area | Responsibility |
| --- | --- |
| `internal/cli` | Commands, flags, deadlines, standard input, report filtering and text, Markdown and JSON output |
| `internal/tui` | Session settings, active operation, cancellation and screen transitions |
| `internal/tui/models` and `internal/tui/styles` | Menu, browser, settings, progress, reports and read-only Calibre inventory |
| `internal/operations` | Discovery, worker scheduling, validation, repair, recovery and reviewed folder moves |
| `internal/report` | Exclusive report creation, unique interactive filenames, escaping and final write checks |
| `ebook-mechanic-lib/pkg/ebmlib` | Validation, repair previews, checked candidate generation and domain types |

The module pins the library in `go.mod`. Local workspaces may override it during
development. Standalone tests and release builds disable workspace overrides.

## From selection to result

1. A directory scan finishes before work begins. The scanner rejects malformed
   options, filters entries and sorts the paths. An explicit multi-file selection
   bypasses directory discovery. Repair planning checks identities and duplicate
   inputs before dispatch.
2. The batch coordinator assigns work to a bounded pool. Task and completion
   channels are unbuffered. A single buffered progress slot holds the latest
   update. Progress can skip intermediate counts. Final results come from the
   completed work, independently of progress messages.
3. Each file gets a deadline. Cancellation stops admission and drains active
   work. The interactive coordinator uses a run identifier to reject stale
   completions. A stop-on-error batch marks unstarted work as skipped.
4. Aggregation preserves one outcome for each planned file, including
   unfinished work. CLI reporting and the interactive screens use these
   results. A reporting failure can follow a completed repair.

## Resource use

The scheduler limits workers to 64 and bounds estimated concurrent input work
to 1 GiB. It reserves 512 MiB per EPUB. PDF cost is six times file size, with
a floor of 32 MiB and a ceiling of 1 GiB. These estimates exclude runtime,
parser and reporting overhead. They do not guarantee a process memory limit.

Standard input goes to a limited temporary file. Detailed batch JSON v2
stores completed rows in a private temporary file before discarding large
details. The final writer copies them in sorted path order, adding rows for
unstarted work. Summary mode keeps counts and recovery details. Detailed
legacy reports and interactive results remain in memory.

## File changes

The macOS publisher takes an advisory lock, clones the original into a
private transaction directory and prepares a separate candidate. It requires
every promised automated action to complete, checks the finalized candidate,
writes intent and rechecks identities and content before exchanging names.
Other platforms refuse in-place repair. A post-exchange failure requires
[recovery review](adr/0008-verified-repair.md).

CLI report destinations are reserved before in-place repair. The caller
checks formatting, write and finalization errors. The terminal menu creates
a separate file for each save. Neither interface schedules automatic removal
or cleanup after a failed operation.

Calibre scanning reads folders. On macOS a separate command can review one
unmanaged folder, obtain fresh approval, recheck the plan and move the folder
under a private quarantine directory. Restoration checks the journal and
requires an unoccupied destination and new approval.

See the [command guide](CLI_REFERENCE.md) for limits and output fields, and the
[decision index](ADR_INDEX.md) for the history of these choices.
