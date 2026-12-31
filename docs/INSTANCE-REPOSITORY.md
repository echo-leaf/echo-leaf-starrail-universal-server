# Instance repository

The `internal/instance` package is the durable metadata layer for hosted runtime instances. It does not launch processes, load adapter code, or claim game-client compatibility.

## Storage

Records are stored through the existing `store.Profiles` interface under the `instance:` key prefix. This reuses the JSON store's existing atomic-write, backup, and corrupt-store protections rather than introducing a second persistence format.

Each record contains:
- a schema version and stable instance ID;
- a display name and declarative engine profile ID;
- desired state (`running` or `stopped`);
- observed state (what SUS last verified);
- a monotonically increasing record revision;
- creation/update timestamps and an optional last error.

The decoder rejects unknown fields, malformed records, mismatched storage keys, and any non-whitespace trailing JSON data. A future schema change must use an explicit migration; it must not silently reinterpret old records.

## Desired versus observed state

Desired state records operator intent. Observed state records what the runtime has actually confirmed. They are deliberately separate: setting desired state to `running` does not mean a process is running or ready.

After a SUS restart, `MarkForRecovery` changes records previously observed as `starting`, `running`, `unhealthy`, or `stopping` to `recovery_required`. It preserves desired state and records why reconciliation is needed. It does not trust or persist a PID, signal a process, or automatically restart anything. A later recovery manager must verify process identity and engine readiness before changing observed state.

## Concurrency and failure model

A `Repository` serializes its own operations with a mutex. The underlying `store.Profiles` API offers atomic individual writes but does not provide transactions or compare-and-swap. Therefore, use exactly one repository instance per store per SUS process, and do not have multiple SUS processes write the same store concurrently. The production server also holds a non-blocking OS-level lock at `.sus-server.lock` inside the data directory, so a second SUS server process exits before opening the JSON store. This does not add cross-process transactions to the store API or protect custom programs that bypass server startup.

`MarkForRecovery` updates records individually, not as one transaction. If a write fails partway through, it returns the number already updated and the error. It is safe to run again: records already marked `recovery_required` are left unchanged.

## HTTP control surface

The server exposes bearer-token-protected metadata endpoints when an instance repository is configured:

- `GET /api/instances` — list records;
- `POST /api/instances` — create a record with `id`, `name`, and `profile_id`; the ID must refer to a validated stored engine profile when using the production server;
- `GET /api/instances/{id}` — read one record;
- `PUT /api/instances/{id}/desired` — update desired state.

These endpoints only manage durable metadata. Setting desired state to `running` does not launch a process, install an artifact, or mark observed state as running. Process orchestration will be a separate layer with explicit profile validation and readiness checks.

At server startup, SUS runs `MarkForRecovery` before accepting requests. This safely flags records from a previous active state; it does not signal or relaunch old processes.

## Current boundary

The repository and metadata API are wired into server startup, but no per-instance process manager or adapter lifecycle is connected yet. The metadata endpoints are not an engine launcher. Those integrations require separate tests and must not be inferred from repository/API tests.
