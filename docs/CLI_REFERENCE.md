# Command guide

Use the local binary produced by the [build instructions](../README.md).
The following commands read generated test books. The batch example returns
status 1 because the test folder deliberately includes invalid books.

~~~sh
./build/ebm validate internal/operations/testdata/minimal.epub --format json
./build/ebm validate - --type epub < internal/operations/testdata/minimal.epub
./build/ebm batch validate internal/operations/testdata --format json --json-version 2
./build/ebm repair --help
./build/ebm batch repair --help
~~~

## Validation and repair

The validate and repair commands each take one book. A lone book path means
validate. A directory means recursive batch validation. Use a single dash and
the type option for standard input. Accepted types are epub and pdf.
Standard input is streamed to a private temporary file. Validation inputs are limited to
256 MiB, with declared EPUB sizes of at most 64 MiB per member and 512 MiB total.

Repair always verifies the candidate and protects the original. Validation-only
builds return an error for repair. An already valid book is unchanged. An
unresolved book, incomplete action list or failed verification cannot be published.
By default the backup base is the book's parent directory. The base selected
by `--backup-dir` must be on the source volume. Each snapshot uses the original
basename inside a private `.ebm/backups/repair-*` directory under that base.
Use --aggressive only after deciding that missing content is an acceptable risk.
Single-file validation and repair use deadlines of 30 and 60 seconds respectively.
Cancellation can wait on a blocking library or filesystem call.
See [recovery](adr/0008-verified-repair.md).

## Batch selection and scheduling

The batch validate and batch repair commands each accept one directory.

| Option | Behavior |
| --- | --- |
| --recursive | Enabled by default. Set to false for direct children. |
| --max-depth | A direct child is depth 1. The default of -1 has no depth limit. |
| --ext | Restrict to epub or pdf, case insensitive, with or without a dot. |
| --ignore | Match a shell pattern against a basename or root-relative path. Quote globs for the shell. |
| --jobs | Request 1–64 workers. Defaults to available Go parallelism capped at 64. The file count and estimated memory budget limit active work. |
| --timeout | Positive seconds per file. Validation defaults to 30 and repair to 60. Blocking library calls may finish later. |
| --continue-on-error | Defaults to true. False stops admission after a failure. Work already running is reconciled. |
| --progress | auto uses a terminal bar, simple prints updates to standard error, none suppresses progress. |
| --summary-only | Omit detailed book reports. Version 2 retains repair recovery paths. |

Discovery skips hidden descendants, links, reports, INVALID and .ebm directories.
Directory repair also skips names ending in _original before the extension.
Review a legitimate title with that suffix separately. An unreadable scan,
an empty selection or malformed options cannot start a batch repair.

## Reports

For validation and repair, select text, json or markdown with --format.
Standard output is the default. Recovery and quarantine print their own
messages and reject report formatting, output and issue filter flags.
The --output option reserves a new .txt, .md, .markdown or .json report.
Its extension does not select the format. The flags --min-severity, --severity
and --max-errors filter displayed issues. Explicit severities take precedence.
Accepted severities are info, warning and error. Zero means no error limit. Filtering leaves the overall verdict intact.
The --verbose flag adds run details to standard error.

Batch JSON defaults to the legacy layout. With --format json and --json-version 2,
the `files` array is ordered by path. The counts `successful`, `failed` and `unfinished`
sum to `planned`. Unfinished includes skipped and cancelled. Individual status
values are valid, unchanged, repaired, invalid, manual_required, failed, cancelled,
skipped and recovery_required. The batch field `duration_ms` uses milliseconds.
The `Duration` field in an individual validation report uses nanoseconds.
A row can carry a diagnostic, backup, actions, validation and issue counts before and after
filtering. [Outcome meanings](ERROR_CODES.md) explain what to inspect.
A scan failure returns an error before file outcomes are available.

Status 0 means all requested processing and reporting succeeded. Status 1
includes invalid books, unsupported operations, interruptions and reporting
failures. After a report failure inspect the listed recovery locations before
doing anything else. A delivery failure can leave an empty or partial report.
Use a fresh filename and check the exit status before consuming JSON.

### Large JSON reports

For detailed batches, select JSON version 2. Completed file details go to a private
temporary file and are copied to the report in sorted path order. Memory still
includes the paths, recovery information and active work. Allow temporary space
for the detailed rows in addition to the final report. A staging failure stops
new work and returns an error. Check reported backups before retrying repairs.
Summary mode skips the temporary file. Legacy JSON and human-readable detailed
reports retain their results in memory.

## Recover a book on macOS

Use the `recover` command with the live book as its positional argument and
the exact snapshot file from the repair report as `--backup`. The default
is a read-only preview. Keep the original directory layout and the adjacent
`intent.json`. Recovery verifies the recorded paths and original digest,
compares the live bytes with the original and candidate digests and revalidates
a matching repaired candidate. Later edits require manual review.

To inspect the original separately, add `--copy-to` with a fresh path on the
same volume. Keep the original extension and select an existing, unmanaged
parent directory. This creates a copy of the original, which may still have
the defects that prompted repair. Existing destinations are refused. The
live book and repair records remain in place. If the command reports a copy
was created but verification failed, keep it separate and investigate
before using it. See the
[recovery decision](adr/0008-verified-repair.md) for interrupted exchanges.

## Reversible quarantine on macOS

The quarantine command reviews one folder. Pass --unmanaged only for a folder
outside any managed collection. A detected Calibre database blocks the operation.
The folder may contain only regular, singly linked cover.jpg, cover.jpeg,
cover.png and metadata.opf files. A completely empty folder needs --empty.
A link, extra entry, unreadable file or nested directory blocks the move.

Without --apply the command only prints a preview. With --apply it prints
the exact paths and a fresh phrase. Type that phrase in the same session
to approve. The tool rechecks the folder, then moves it intact under the same
parent in .ebm/quarantine. No parent is removed. Keep the printed path and
the hidden journal together. Use the quarantine command on that stored path
with --unmanaged and --restore to review undo. Include --empty again if needed.
Restoring requires its own --apply and fresh approval. A changed folder or
occupied destination stops the move. Keep other applications closed throughout.

## Shell completion

The completion command accepts bash, zsh, fish or powershell. It sends the
generated script to standard output. Review the script before loading it
into a shell.
