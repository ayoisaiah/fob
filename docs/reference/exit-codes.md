# Exit Codes

`fob` returns distinct exit codes so scripts can handle failure modes cleanly.

| Code | Meaning |
| --- | --- |
| `0` | Success. |
| `1` | General or unexpected error. |
| `2` | No matching authenticator found for the query. |
| `3` | Ambiguous match (multiple accounts matched when a single match is required). |
| `4` | Operation cancelled by the user. |
| `5` | Vault unlock failed (incorrect password or tampered vault). |
| `6` | Vault does not exist yet. |
| `7` | Invalid CLI usage or arguments. |
| `8` | Vault is busy (locked by another process) or was changed by another process. |
| `130` | Interrupted (`SIGINT`). |
