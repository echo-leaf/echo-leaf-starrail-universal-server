# Compatibility policy

A version label is not proof of compatibility. SUS uses evidence-based status values.

| Status | Meaning |
| --- | --- |
| `unsupported` | No working adapter is implemented or verified. |
| `experimental` | Adapter work exists but has not passed the full test suite. |
| `tested` | A specific client build passed documented integration tests. |
| `deprecated` | Previously tested but no longer maintained. |

## Current status

| Version | Status | Client build | Evidence |
| --- | --- | --- | --- |
| 5.0 | unsupported | none | Placeholder metadata only. |

A future compatibility record must include the exact client build identifier, adapter revision, test date, supported capabilities, known limitations, and reproducible test results. Never infer compatibility from a marketing version number alone.
