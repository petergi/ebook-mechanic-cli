# Reading errors and outcomes

A validation issue has a code, message and severity. Some issues also identify
a file and line. The pinned library supplies these fields. A command failure,
such as an inaccessible file, can occur before a validation report exists.

| Batch outcome | Meaning and next step |
| --- | --- |
| `valid` | The validation checks passed. |
| `unchanged` | The input already passed validation. No repair was needed. |
| `repaired` | The checked candidate replaced the input. Review the book and retain its backup. |
| `invalid` | Validation failed or a candidate did not pass the checks. Review the issues. |
| `manual_required` | No suitable automated repair was available. Inspect the original. |
| `failed` | An operation failed, for example during preflight or backup. Read the diagnostic. |
| `cancelled` or `skipped` | Work was interrupted, timed out or never started following a stop. Inspect completed items before retrying. |
| `recovery_required` | An exchange may have happened. Inspect the [repair record](adr/0008-verified-repair.md) before further changes. |

A batch can contain several kinds of outcome. In JSON v2 the failed count
includes recovery cases. Unfinished work has its own count. Display filters
cannot turn a failed validation into a success.

See [command output and exit status](CLI_REFERENCE.md) and the
[library error reference](https://github.com/petergi/ebook-mechanic-lib/blob/v0.4.2/docs/ERROR_CODES.md).
The actual report is authoritative for the specific book and library version.
