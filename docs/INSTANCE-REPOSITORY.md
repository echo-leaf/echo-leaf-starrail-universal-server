# Instance repository and runtime

The `internal/instance` package stores durable instance metadata. The optional `internal/instanceruntime` manager owns one supervised engine process per instance for the lifetime of the current SUS process.

## Storage model

Instance records are stored through the existing `store.Profiles` interface under the `instance:` key prefix. Each record contains:
- schema version, stable ID, display name, and engine profile ID;
- desired state (`running` or `stopped`);
- observed state (what SUS last verified);
- revision, creation/update timestamps, and optional last error.

The decoder rejects unknown fields, malformed records, mismatched storage keys, and trailing JSON values. A schema change requires an explicit migration.

Desired state records operator intent; observed state records runtime evidence. Setting desired state to `running` alone does not launch a process or prove readiness.

## HTTP control surface

When the instance repository is configured, bearer-token-protected endpoints expose:
- `GET /api/instances` — list records;
- `POST /api/instances` — create a record with `id`, `name`, and `profile_id`;
- `GET /api/instances/{id}` — read one record;
- `PUT /api/instances/{id}/desired` — update desired state.

When `SUS_ENGINE_ROOT` is set to an existing directory, the runtime endpoints are also enabled:
- `POST /api/instances/{id}/start` — launch the installed profile executable and wait for readiness;
- `POST /api/instances/{id}/stop` — stop a process owned by this SUS process;
- `GET /api/instances/{id}/runtime` — return the current process snapshot, including PID and log tail when managed by this SUS process.

Engine profiles are managed through `/api/engine-profiles`; see [ENGINE-PROFILES.md](ENGINE-PROFILES.md). Each instance's `profile_id` must reference a stored profile.

## Process lifecycle and readiness

The runtime requires the engine to be preinstalled under `$SUS_ENGINE_ROOT/<profile-id>/`. It launches the executable directly with the profile's argument vector; it does not download or extract artifacts, install dependencies, invoke a shell, or execute arbitrary commands.

Before launch, SUS checks the declared GOOS/GOARCH against the current runtime and confines executable and working-directory paths beneath the profile directory, including symlink resolution. Readiness supports process, HTTP, and TCP probes. HTTP accepts only 2xx responses and does not follow redirects. Network probes are restricted to localhost/loopback addresses.

While desired state remains `running`, SUS monitors process exit and readiness. Unexpected process exit is recorded as `crashed`; a failed readiness check can mark an instance `unhealthy`, and a later successful check can restore `running`. Monitoring does not automatically restart a process.

Only child processes started by the current SUS process can be stopped. SUS never attaches to or signals a PID recovered from persistent metadata.

## SUS restart and recovery

At startup, `MarkForRecovery` changes records previously observed as `starting`, `running`, `unhealthy`, or `stopping` to `recovery_required`, preserving desired state and recording an explanation. This is a conservative metadata operation: it does not trust old PIDs, signal processes, or automatically restart engines.

An operator may set desired state to stopped or explicitly request a new start. Setting desired state to stopped does not signal or terminate a process left behind by the previous SUS process. Starting the instance launches a new process from the installed profile; SUS does not adopt the old process. If a previous engine process survived an abrupt SUS termination, it may remain orphaned and must be handled separately by the operator. Graceful SUS shutdown asks the current runtime manager to stop processes it owns.

## Concurrency and failure model

A repository serializes its own operations with a mutex. The underlying store provides atomic individual writes but no cross-process compare-and-swap or transactions. Use one repository instance per store per SUS process. The production server also acquires an OS-level lock in its data directory to prevent a second SUS server from opening the same store concurrently.

`MarkForRecovery` updates records individually, not transactionally. If a write fails partway through, it returns the count already updated and the error; it is safe to run again.

## Validation limits

Native runtime validation to date covers a Vivo V2118A running Android 14, Termux, and Android ARM64 using the repository's Demo Engine. This validates that specific device/setup and test engine only. It does not establish compatibility with arbitrary Android devices, third-party engines, real game clients, or proprietary protocols. Full-device reboot and extended soak testing remain separate validation tasks.
