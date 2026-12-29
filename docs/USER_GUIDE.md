# Interactive guide

Start the [built executable](../README.md) without arguments. Use the arrow keys
and Enter to choose an operation. Press Esc to return from the browser.
On the main menu, Esc or q exits.

## Select the right operation

| Menu choice | How to use it |
| --- | --- |
| Validate EPUB/PDF | Enter opens a folder or checks a selected book. Start here to see which issues the library detects. |
| Repair EPUB/PDF | Enter on a book starts repair. Choose an unmanaged copy on a supported macOS volume. |
| Validate Multiple Files or Repair Multiple Files | Enter opens a directory or toggles a book. Space toggles and advances. Press a to select visible files, A to clear the selection and s to submit. |
| Batch Validate Directory or Batch Repair Directory | Right opens a folder. Enter chooses the highlighted directory for recursive processing. Hidden descendants, linked entries and managed output directories are skipped. |
| Calibre Library Scan | Select a library directory for a read-only inventory. |
| Settings | Change the worker count with + or -. Space on the aggressive repair row toggles that option. Enter applies settings for this session. Esc returns without saving. |

Backspace takes the browser up one directory. The period key toggles hidden
entries in the browser. Showing a hidden file does not change the recursive
scan rules. Check the selection before submitting a repair.

The worker setting starts at the Go runtime's available parallelism, capped
at 64. File count and the scheduler's memory estimate can reduce active work.

Close other applications using the books. In-place repairs require verified
backups and a passing check of the finished candidate. Aggressive reconstruction
can discard content even when a book passes validation. For a custom backup base,
use the [command interface](CLI_REFERENCE.md).

## Review and save results

Ctrl+C requests cancellation during processing. Wait for active work to finish.
A cancelled batch can include published repairs. A single result opens its report.
After a batch, press Enter to review the details. An unchanged book was already
valid. Check errors and unfinished items separately from completed repairs.
During directory repair, names ending in `_original` before the extension
are treated as possible older backups. The progress summary counts these
skips and the saved batch report lists the paths. Inspect any legitimate
titles matching that pattern separately.

For a single repair, the **Repair Report** wraps long paths and actions
inside its border as you resize the terminal. If the report is taller than
the window, use Up and Down to scroll one line at a time. The title shows
the visible line range when space permits. Enlarge the window if you see a
resize prompt.

When a validation report is available, **Post-repair Validation** shows
the result after a successful repair that changed the book. If the book
was already valid or the repair failed, the heading is **Validation**.
A failed repair also shows the backup path if a backup was retained.

- Scroll with Up and Down. For single validation reports, the number keys 1–4 select all
  issues, errors, warnings and information. For batches the order is invalid,
  errored, valid and all.
- Press s to save a new text report under `reports` in the working directory.
  Press o to request the system viewer. It saves a report first if needed.
  A report records the outcome. Only the backup contains the original book.
- Enter or Esc on a report returns to the menu. Press q to quit.

Keep the recovery directory until you have inspected the book. If a repair
stopped midway, follow [verified recovery](adr/0008-verified-repair.md) before
deciding whether to retry.

## Inspect a Calibre collection

The scan looks for an author directory above each book directory. It checks
directory entries and filenames without editing the catalogue. Tab or a
horizontal arrow cycles through books without ebook files, books without
metadata and empty author folders. Press s to save a Markdown report including
empty book folders and scan warnings. A warning count on screen means the
inventory may be incomplete. Scroll with Up and Down in each category.
Press Esc or q to return to the menu.

A warning can mean an inaccessible directory, an unrecognized file or a link.
Review warnings before drawing conclusions about missing files. Manage the
collection through Calibre. The separate [quarantine command](CLI_REFERENCE.md)
is for individually reviewed, unmanaged folders only.
