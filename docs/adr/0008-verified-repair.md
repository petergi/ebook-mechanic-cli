# 0008 · Verified repair with recoverable originals

## Status

Accepted. This policy supersedes the optional in-place safeguards in decision 0007.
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

After an interruption, preview the state using the macOS recovery command
described in the [command guide](../CLI_REFERENCE.md). It checks the original
snapshot against `intent.json` and compares the live book with both digests.

| Observation | Interpretation |
| --- | --- |
| Original matches | The original is present at the live path. |
| Candidate matches | The repaired bytes are present. Revalidation and manual inspection matter even if the committed record is missing. |
| Neither matches | Preserve later edits and investigate. Automatic recovery refuses this state. |
| Intent missing | There is no verified exchange plan for this attempt. Retain everything for manual inspection. |

With a verified record, the optional copy operation clones the snapshot to a
new location on the same volume. It never swaps the original back into place.
Do not retry a repair merely to recreate a failed report.
