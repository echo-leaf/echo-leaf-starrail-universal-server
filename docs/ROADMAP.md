# Roadmap

The roadmap is mobile-host-first and evidence-based. SUS is a hosting/control plane; a separate, license-reviewed engine is responsible for game protocol behavior. Generic infrastructure is useful only when it enables a verifiable runtime or client/server combination.

## Stage 0 — Engineering baseline
- [x] Go HTTP service scaffold and health/version endpoints.
- [x] JSON-backed persistence and basic profile API.
- [x] Schema-versioned generic player model and v1-to-v2 migration.
- [x] Adapter registry contract.
- [x] Request IDs, request logging, panic recovery, and bounded JSON input.
- [x] Loopback-only bind guard.
- [x] Conservative runtime diagnostics endpoint for Android/Linux/PRoot hints.
- [x] Supported Go toolchain matrix (Go 1.26 and 1.27) and formatting enforcement.
- [x] Sync the parent directory after atomic rename so the new profile file's directory entry is durably committed where the filesystem supports it.
- [x] Preserve the previous known-good profile store as a durable `profiles.json.bak` snapshot before each update; reject corrupt stores without silently overwriting the original.
- [x] Implement and CI-validate the explicit restore flow and regression tests. GitHub Actions run `52683139600` passed both Go 1.26/1.27 test jobs and all Android ABI/Linux ARM64 build jobs on 2026-12-30. Android-device restore-endpoint verification is still pending; the current backup is one generation. Multi-generation backup rotation remains future work.
- [x] Avoid generic-profile/player-profile storage key collisions with separate key namespaces and legacy reads.
- [x] Strict schema decoding to prevent silent field loss.

## Stage 1 — Android runtime proof
- [x] Add CI cross-builds for Android ARM64, ARMv7, x86_64 and x86 (buildability only).
- [x] Build and run the Go server natively inside Termux on the user's ARM64 Android 14 device without root (device smoke test completed).
- [x] Verify `/api/runtime` reports `android` / `arm64`, `android-native`, and Termux on the user's Android 14 device.
- [x] Verify health API, profile persistence across a full SUS process restart, and clean shutdown on that device.
- [ ] Separately test Linux ARM64 inside an ARM64 PRoot distribution.
- [ ] Confirm the service stays attached to the active PRoot session and shuts down cleanly.
- [x] Add native Termux start/stop helpers with local health verification, private token generation, optional wake-lock acquisition, and graceful SIGTERM shutdown; document Vivo/Android background settings in `docs/ANDROID-TERMUX-RUNBOOK.md`.
- [x] Document native Android/Termux versus Linux/PRoot binary selection and the tested Vivo deployment layout in `docs/ANDROID-TERMUX-RUNBOOK.md`.

## Stage 2 — Mobile process hosting
- [x] Add durable per-instance desired/observed state, restart-recovery marking, and bearer-token-protected metadata routes; implementation and tests are under review in PR #3.
- [x] Add durable declarative engine-profile storage and authenticated create/get/list endpoints; require existing engine profiles when creating production instances.
- [x] Add an opt-in per-instance runtime registry using one supervisor per instance, authenticated start/stop/status endpoints, and executable/working-directory symlink confinement. Requires preinstalled engine files beneath `SUS_ENGINE_ROOT`; startup and periodic readiness probes are implemented.
- [x] Reject engine profiles whose declared GOOS/GOARCH do not match the host runtime before process launch; expose this preflight failure as HTTP 409 with a clear device-runtime message.
- [x] Monitor unexpected child-process exits and reconcile desired-running instances to `crashed`; preserve expected-stop behavior and report exit details.
- [x] Add bounded process, HTTP (2xx), and TCP readiness probes; record `unhealthy` on timeout and `crashed` when the process exits before readiness.
- [x] Recheck profile readiness every 10 seconds; transition `running` → `unhealthy` on failed probes and restore `running` after recovery.
- [ ] Add explicit automatic-restart policy, crash-loop limits, and Android boot integration.
- [x] Implement supervisor core with start/stop, bounded logs, exit status, and interrupt-then-kill timeout.
- [x] Merge child environment overrides deterministically; validate environment keys and executable permissions; copy caller-owned argument/environment slices.
- [x] Add an independent loopback demo engine and health endpoint for end-to-end process-hosting smoke tests.
- [x] Wire supervisor to bearer-token-protected local status/start/stop/restart routes (requires a 32+ character secret; loopback bind remains enforced).
- [x] Add writable-data-directory preflight, Android ABI mapping, Go runtime diagnostics, filesystem capacity reporting, a non-fatal low-space startup warning, and actionable executable-permission checks.
- [x] Add host-side lifecycle safety tests for Termux helper lock contention, PID identity mismatch, and stale PID cleanup; run them in CI.
- [x] Close all manager-owned instance processes on SUS shutdown; reject starts after runtime closure and cover the lifecycle with tests.
- [x] Keep readiness probes outside the manager lock; cancel pending startup immediately on stop/shutdown and cover the race with tests.
- [x] Reject engine binaries without execute permission before process creation, with an actionable Android/Termux diagnostic.
- [x] Integrate profile-driven readiness probes and startup timeouts; process-alive is not confused with engine-ready.
- [x] Execute the demo-engine start/status/health/stop test on the Vivo Android 14 / Termux ARM64 device; multi-hour lock-screen/background survival observations also passed.
- [x] Execute a full per-instance lifecycle test on the Vivo: profile/instance creation, start/readiness/runtime inspection, stop, and child exit verification.
- [x] Execute controlled SUS SIGKILL recovery validation while an instance was running: surviving child process remained healthy, restarted SUS marked the record `recovery_required`, and runtime inspection rejected ownership with HTTP 409; formal SUS on port 8787 remained healthy.
- [x] Add a read-only Termux status helper for PID identity, health, runtime diagnostics, filesystem capacity, engine-root presence, and authenticated instance inventory.
- [ ] Complete a 30-minute continuous-run soak test and a full Android device reboot/recovery test on the Vivo.
- [ ] Test foreground/background behavior and recovery on additional named Android versions and vendors.

## Stage 2.5 — Declarative engine profiles (new priority)
- [x] Define a versioned engine-profile schema: runtime, dependencies, ABI, files, checksums, data paths, launch args, readiness probe, stop policy and license metadata (metadata model and validation only).
- [x] Add profile validation; dry-run device preflight remains pending and never executes install scripts.
- [ ] Support ordered dependency checks and multi-process dependency declarations without implicit shell execution.
- [ ] Add safe staged updates: backup → stage → verify hashes → switch → readiness check → rollback on failure.
- [ ] Record immutable artifact URL/revision/checksum and the exact resource snapshot fingerprint.
- [ ] Create a minimal mock engine profile for CI lifecycle tests before integrating any third-party engine.

## Stage 3 — Adapter and compatibility harness
- [ ] Adapter lifecycle: initialization, validation, shutdown, and health reporting.
- [ ] Capability negotiation and exact client-build matching.
- [ ] Versioned fixture format and deterministic compatibility tests.
- [ ] Record client platform/build, adapter revision, runtime target, data snapshot fingerprint, and test date.
- [ ] Reject unknown client builds instead of guessing compatibility.

## Stage 4 — Engine integration
- [x] Review public Android-hosting tutorial structure and record risks in RESEARCH-ANDROID-HOSTING.md.
- [x] Validate generic SUS + independent demo-engine hosting end-to-end on native Termux ARM64 before attempting any Linux/PRoot fallback (health, start/status/stop, lock-screen observation; demo engine only, not a game engine).
- [x] Keep LunarCore-on-Android as a historical deployment-structure reference only; do not copy mutable nightly downloads, unpinned dependencies or destructive update behavior.
- [x] Review reusable open-source backends and server panels (GameAP, Nakama, Colyseus, March7thHoney, hsr-local and Himeko-Nova-SR); document license, platform and integration limits in docs/REUSE-CANDIDATES.md. No third-party code copied.
- [ ] Test a legally usable engine on native Termux ARM64 only after profile validation and runtime preflight.
- [ ] Run a separately licensed candidate in ARM64 PRoot only if native Termux dependencies prevent execution; do not merge third-party code/assets without license review.
- [ ] Verify Android-client connectivity separately from Android server hosting.

## Stage 5 — Independent simulation and test harness
- [ ] Build a self-contained turn-based demo protocol with original data and no HSR client compatibility.
- [ ] Add fixture-based regression tests and deterministic gameplay simulations.
- [ ] Keep any future third-party integration disabled unless the owner has explicit written authorization and the license permits it.

## Stage 6 — Product experience
- [ ] Local Android status/diagnostic UI.
- [ ] Export/import and backup management.
- [ ] Optional remote hosting only after authentication, TLS, rate limiting, and access-control review.

## Scope notes
- The generic simulation module is an example fixture, not a compatibility milestone.
- A server process running on Android does not prove Android game-client compatibility.
- SUS will not claim or pursue HSR 5.0 private-server compatibility absent explicit written authorization; no current adapter or client integration test exists.
- Android ABI cross-builds are not device support guarantees.
- No project is considered fully compatible without named-build integration tests and per-feature regression evidence.
- See RESEARCH-ANDROID-COMPATIBILITY.md.
- See RESEARCH-ANDROID-HOSTING.md for the tutorial audit and declarative engine-profile direction.
- See examples/engine-profile.example.json for a non-runnable metadata template.
- See ARCHITECTURE.md and COMPATIBILITY.md.
