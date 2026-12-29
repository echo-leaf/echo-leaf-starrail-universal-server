# Roadmap

The roadmap is compatibility-first. Generic infrastructure is useful only when it enables a verifiable client/server combination.

## Stage 0 — Engineering baseline
- [x] Go HTTP service scaffold and health/version endpoints.
- [x] JSON-backed persistence and basic profile API.
- [x] Schema-versioned generic player model and v1-to-v2 migration.
- [x] Adapter registry contract.
- [x] Request IDs, request logging, panic recovery, and bounded JSON input.
- [x] Loopback-only bind guard.
- [x] Conservative runtime diagnostics endpoint for Android/Linux/PRoot hints.
- [x] Supported Go toolchain matrix (Go 1.26 and 1.27) and formatting enforcement.
- [ ] Durable storage envelope, fsync, corruption handling, and backup rotation.
- [x] Avoid generic-profile/player-profile storage key collisions with separate key namespaces and legacy reads.
- [x] Strict schema decoding to prevent silent field loss.

## Stage 1 — Android runtime proof
- [ ] Build and run natively inside Termux on ARM64 Android 14 without root.
- [ ] Verify `/api/runtime` reports the expected Android/ARM64 target on the user's device.
- [ ] Verify health API, profile persistence, restart recovery, and clean shutdown on-device.
- [ ] Separately test Linux ARM64 inside an ARM64 PRoot distribution.
- [ ] Confirm the service stays attached to the active PRoot session and shuts down cleanly.
- [ ] Document which binary belongs to which runtime; do not label Linux/glibc as native Android.

## Stage 2 — Adapter and compatibility harness
- [ ] Adapter lifecycle: initialization, validation, shutdown, and health reporting.
- [ ] Capability negotiation and exact client-build matching.
- [ ] Versioned fixture format and deterministic compatibility tests.
- [ ] Record client platform/build, adapter revision, runtime target, data snapshot fingerprint, and test date.
- [ ] Reject unknown client builds instead of guessing compatibility.

## Stage 3 — Authorized version adapter
- [ ] Select one target client build with public documentation or explicit authorization.
- [ ] Implement only documented/authorized data and message contracts.
- [ ] Add fixture-based regression tests before enabling the adapter.
- [ ] Keep incompatible client builds isolated behind their own adapters.
- [ ] Mark a version tested only after repeatable client integration succeeds.

## Stage 4 — Product experience
- [ ] Local Android status/diagnostic UI.
- [ ] Export/import and backup management.
- [ ] Optional remote hosting only after authentication, TLS, rate limiting, and access-control review.

## Scope notes
- The generic simulation module is an example fixture, not a compatibility milestone.
- A server process running on Android does not prove Android game-client compatibility.
- Version 5.0 remains unsupported; no current SUS adapter or client integration test proves otherwise.
- See ARCHITECTURE.md and COMPATIBILITY.md.
