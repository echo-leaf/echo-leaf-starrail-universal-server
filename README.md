# StarRail Universal Server (SUS)

SUS is an experimental, version-adaptable server framework scaffold. It currently provides a small HTTP management API, JSON-backed profile storage, version metadata, a pluggable adapter contract, and a versioned generic player-data model.

> **Compatibility notice:** this repository is not a playable private server and does not currently implement any proprietary game protocol. Version 5.0 is explicitly marked `unsupported`. No client build has passed an integration test.

## Current features

- Go HTTP service using only the standard library.
- Health endpoint: `GET /health`.
- Version status endpoints: `GET /api/versions` and `GET /api/versions/{version}`.
- Generic profile endpoints: `POST /api/profiles` and `GET /api/profiles/{id}`.
- Typed player profile endpoints: `PUT /api/player-profiles/{id}` and `GET /api/player-profiles/{id}`.
- JSON file persistence with atomic replacement.
- Validated, schema-versioned version manifest; the API reads version status from this manifest.
- Adapter registry contract for isolated version-specific implementations.
- Generic player profile structures for characters, equipment, and inventory.
- Explicit player profile schema migration from v1 to v2, with backup listing and restore endpoints.
- Deterministic generic turn-based simulation module (strike, guard, heal) with repeatable ordering.
- Structured JSON logs, graceful shutdown, and a loopback-only bind guard until authentication/TLS are implemented.
- Per-request trace IDs, request logs, panic recovery, and JSON request validation with a 1 MiB limit.
- Unit tests for manifest validation, storage persistence, player migration, and HTTP middleware.
- GitHub Actions workflow for formatting, static analysis, and tests.

## Run

Requires Go 1.22 or newer:

```sh
go test ./...
go vet ./...
go run ./cmd/server
```

The service listens on `127.0.0.1:8787` by default.

Environment variables:

- `SUS_ADDR`: listen address (default `127.0.0.1:8787`).
- `SUS_DATA_DIR`: data directory (default `data`).
- `SUS_MANIFEST`: version manifest path (default `internal/versioning/manifest.json`).

## JSON write requests

Write endpoints require `Content-Type: application/json`. Request bodies are limited to 1 MiB; oversized requests return HTTP 413 and malformed JSON returns HTTP 400. Every response includes an `X-Request-ID` header. The server logs request method, path, status, response bytes, and duration without logging request bodies.

## Player profile API

Create or replace a typed player profile:

```sh
curl -X PUT http://127.0.0.1:8787/api/player-profiles/demo \
  -H 'Content-Type: application/json' \
  -d '{"schema_version":2,"id":"demo","display_name":"Demo","level":10,"characters":[],"equipment":[],"inventory":[]}'
```

Read a profile (supported v1 records are migrated to v2 on read, after a one-time backup):

```sh
curl http://127.0.0.1:8787/api/player-profiles/demo
```

Migration backups are kept in the JSON store using the key prefix `player-backup:`. List them with `GET /api/player-profiles/{id}/backups` and restore the preserved v1 record with `POST /api/player-profiles/{id}/restore`. The next read runs the validated migration again. This is a development storage mechanism, not a substitute for an external backup strategy.

## Generic simulation module

The independent `internal/sim` package provides deterministic turn resolution for generic actors with strike, guard, and heal actions. It is a framework test module, not a reproduction of any game's proprietary combat rules.

## Android / Termux

See [docs/ANDROID.md](docs/ANDROID.md). This project is designed to be buildable on ARM64 Android through Termux, without root, provided a compatible Go toolchain can be installed.

## Development roadmap

See [docs/ROADMAP.md](docs/ROADMAP.md) and [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md).

## Safety and scope

SUS focuses on a generic, independently implemented framework, test fixtures, and documented compatibility metadata. It does not include copyrighted game assets, account credential collection, anti-cheat bypasses, DRM circumvention, or unauthorized access mechanisms. Any future protocol work must stay within lawful authorization and public documentation or a user-owned test environment.
