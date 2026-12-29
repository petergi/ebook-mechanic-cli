# 0008 · Verified repair with recoverable originals

This policy supersedes the optional in-place safeguards in decision 0007.
In-place repair requires a private backup and a fully validated candidate.
Remove backup and validation bypass flags from scripts. The output flag is for
new reports only. Use validation to inspect an input without repairing it.

The macOS writer requires exclusive use of a regular, singly linked book.
It locks the file, clones the original into a private per-book directory and
writes to a separate clone. Cloning preserves native access controls.
The writer validates the finalized candidate, checks actions and digests,
records intent and exchanges the two file names atomically. Filesystems
without cloning or exchange support cannot publish. The lock is advisory.
Concurrent edits by other tools are unsupported. Aggressive repair can lose
content even when validation passes. Keep all backups until inspection.

## Recovery

The original basename in each backup directory holds the snapshot.
The hidden exchange file holds the displaced original after a successful
exchange and may hold an incomplete candidate on failure. Keep both.
The intent record names the source, backup and exchange paths and their
SHA-256 digests. A committed record confirms a completed exchange.

After interruption compare the live book with the two digests in intent.json.
An original match means the original is present. A candidate match calls for
validation and inspection before accepting the repair. If neither digest
matches, preserve the later edits and investigate. With no intent record,
that attempt did not start an exchange. Recover the verified snapshot into a
fresh destination for review. Never overwrite a later edit or retry a repair
just to recreate a report.
