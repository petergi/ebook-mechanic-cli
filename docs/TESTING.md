# Testing

From the CLI project root, run the local checks below.

~~~sh
make check
make docs-links
make coverage-check
~~~

The final target enforces the existing 95% minimum for each package and exits
unsuccessfully while any package is below it. It uses exact statement counts.
A green test run alone does not establish release readiness.

Use throwaway folders and generated books. The small samples under
internal/operations/testdata come from the sibling library fixture generators.
Run the suite in standalone mode and again with the local library workspace.
The first checks that repair is unavailable without a checked writer. The second
exercises the writer on supported macOS volumes. Tests cover collision refusal,
stale edits, cancellation, failed validation, recovery, interactive operation,
quarantine approval and restoration. Never run a repair test on a personal library.
