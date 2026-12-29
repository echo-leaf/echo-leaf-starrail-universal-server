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


## Required compatibility tuple

A compatibility claim is scoped to this complete tuple, not just a game version:

- client platform and exact client build identifier;
- server engine name, revision, and adapter revision;
- server runtime OS/ABI and Android/PRoot environment, if applicable;
- resource/data snapshot fingerprint;
- feature-by-feature test status and known limitations;
- date, test environment, and reproducible evidence.

## Evidence levels

| Level | Meaning |
|---|---|
| `buildable` | CI produced the binary for the target OS/ABI. |
| `runtime-smoke-tested` | It started on a named device/runtime and health checks passed. |
| `client-connected` | A named client build passed the documented connection/login test in an authorized environment. |
| `feature-tested` | The named capabilities passed repeatable regression tests. |
| `supported` | All required suites passed for the exact compatibility tuple. |

A higher level requires evidence for every lower level. A cross-compiled Android binary is not proof of runtime support; a login is not proof that every gameplay feature works.
