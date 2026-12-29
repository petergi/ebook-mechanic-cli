# Interactive guide

Launch the built ebm executable without arguments. Use the arrows and Enter
to choose an operation. Press Esc to return from the browser.

## Choose a book or directory

- Select Validate EPUB/PDF for a single file. Review the results before
  deciding whether to repair an unmanaged copy.
- In either multiple-file screen, Enter opens a directory or toggles a book.
  Space toggles a file. Press s to submit the selection.
- In a directory operation, use Right to enter a folder and Enter to choose it.
  Hidden descendants, managed output and links are excluded during discovery.
- Settings adjust worker count and aggressive repair. Aggressive reconstruction
  can discard content. All repairs require the checked writer, a supported
  macOS volume, a backup and a passing candidate validation.

## Understand the result

Ctrl+C requests cancellation during processing. Wait for active files to finish.
A cancelled run can include published books. Inspect the batch report with Enter.
Use s on a report to save it in the reports directory. Reports have unique names.
A saved report and a repair backup serve different purposes. Keep recovery
directories until you have inspected any repaired book.

## Inspect a Calibre collection

Choose Calibre Library Scan and select the library directory. The screen is
read-only. Review warnings in the saved report. Unknown contents and links
cannot be classified as disposable. Use Calibre to manage its catalogue.
The [separate quarantine command](CLI_REFERENCE.md) only handles explicitly
unmanaged folders.

See [repair and recovery](adr/0008-verified-repair.md) for interrupted repairs.
