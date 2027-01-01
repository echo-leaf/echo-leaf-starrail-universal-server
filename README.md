# StarRail Universal Server (SUS)

SUS is an experimental Android hosting/control plane and compatibility evidence framework. It is not itself a playable game server or a game protocol implementation.

> Compatibility notice: this repository is not a playable private server and does not implement a Star Rail game protocol adapter. Version 5.0 is explicitly marked unsupported. No client build has passed an SUS integration test.

## Current engineering features

- Go HTTP management API using the standard library.
- Health, runtime-diagnostics, and version metadata endpoints.
- JSON-backed profile storage and typed generic player profile schema.
- Explicit v1-to-v2 migration with backup listing and restore.
- Pluggable adapter registry contract (no production adapter is included).
- Declarative engine-profile metadata validation (runtime targets, dependencies, immutable artifact metadata, paths, readiness and stop policy); no downloaded scripts are executed.
- Example deterministic turn-based simulation package (not game logic).
- Structured JSON logs, request IDs, panic recovery, bounded JSON input, and graceful shutdown.
- Process-supervisor core plus loopback-only engine management endpoints (status/start/stop/restart) protected by a bearer token of at least 32 characters; the operator supplies the external executable.
- Independent loopback demo engine with a health endpoint for end-to-end Termux process-hosting tests.
- Loopback-only bind guard; engine-control routes require a 32+ character bearer token.
- GitHub Actions checks for Go 1.26 and 1.27, formatting, vet, tests, and separate Android/Linux ARM64 cross-build artifacts.

## Important platform distinction

There are three separate questions:
1. Can the server process run on Android ARM64?
2. Can the game client run on Android?
3. Has this exact client build been verified against a matching server adapter?

One does not prove the others. Native Termux binaries and Linux/glibc ARM64 binaries in PRoot are separate runtime targets. See docs/ARCHITECTURE.md.

## Run (development scaffold)

Requires Go 1.26 or newer:

    go test ./...
    go vet ./...
    go run ./cmd/server

The service listens on 127.0.0.1:8787 by default. This is a local management API, not a game gateway. Runtime diagnostics are available at `/api/runtime`.

Environment variables:
- SUS_ADDR: listen address (default 127.0.0.1:8787; non-loopback addresses are rejected).
- SUS_DATA_DIR: data directory (default data).
- SUS_MANIFEST: version manifest path (default internal/versioning/manifest.json).
- SUS_ENGINE_PATH: optional path to an external executable; if set, `SUS_CONTROL_TOKEN` is required.
- SUS_ENGINE_ARGS_JSON: optional JSON string array of arguments (never passed through a shell).
- SUS_ENGINE_DIR: optional working directory for the external process.
- SUS_CONTROL_TOKEN: private random secret of at least 32 characters, sent as `Authorization: Bearer ...`; it is never returned by the API.

See docs/ENGINE-CONTROL.md for authenticated local process-management endpoints and configuration, and docs/ANDROID.md for the demo-engine phone test.

Engine management routes (when an engine is configured): `GET /api/engine/status`, `POST /api/engine/start`, `POST /api/engine/stop`, and `POST /api/engine/restart`. They are bearer-token protected. The engine executable is not included; verify its license and client compatibility separately.

## Android / Termux

See docs/ANDROID.md and the [Vivo Android 14 / native Termux runbook](docs/ANDROID-TERMUX-RUNBOOK.md). The runbook includes the read-only `scripts/termux-status.sh` diagnostic helper, safe start/stop commands, background-operation guidance, and data backup/restore steps. CI produces separate Android ABI binaries and a Linux ARM64 PRoot binary; cross-compilation is not on-device validation.

## Development direction

The roadmap prioritizes Android runtime proof, an adapter lifecycle, exact client-build matching, and repeatable compatibility tests. Generic simulation expansion is not a compatibility milestone.

- Architecture and project direction: docs/ARCHITECTURE.md
- Public project research and revised scope: docs/RESEARCH-ANDROID-COMPATIBILITY.md
- Open-source reuse candidates and integration assessment: docs/REUSE-CANDIDATES.md
- Roadmap: docs/ROADMAP.md
- Compatibility policy: docs/COMPATIBILITY.md

## Official policy boundary

The publisher's published Honkai: Star Rail creator guidance says private servers and protocol-based redirection are not permitted without separate written authorization. SUS therefore does not implement or integrate an HSR private server, client redirector, modified-client login flow, or copied game assets/protocols. The project remains a generic Android process host and independent simulation/test framework. See docs/RESEARCH-ANDROID-COMPATIBILITY.md.

## Safety and scope

SUS focuses on a generic, independently implemented framework, test fixtures, and documented compatibility metadata. It does not include copyrighted game assets, account credential collection, anti-cheat bypasses, DRM circumvention, or unauthorized access mechanisms. Protocol work must stay within lawful authorization and public documentation or a user-owned test environment.
