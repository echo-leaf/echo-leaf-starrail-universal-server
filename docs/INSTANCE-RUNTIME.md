# Per-instance runtime

The `internal/instanceruntime` package provides an in-process registry of independent engine processes. Each instance receives its own `supervisor.Manager`; the existing single-engine supervisor remains unchanged.

## Configuration

Set `SUS_ENGINE_ROOT` to an existing directory. Each installed engine profile must have a directory at:

```text
$SUS_ENGINE_ROOT/<engine-profile-id>/
```

The configured executable and optional working directory are resolved relative to that profile directory. The runtime resolves symlinks and rejects executable or working-directory paths that escape the installation root. Absolute executable paths are rejected by the instance runtime even though profile metadata can represent them. Before launch, SUS verifies that the executable exists as a regular file and has at least one execute bit; missing execute permission produces an actionable diagnostic rather than a generic process-start failure.

The engine must already be installed. This feature does not download artifacts, unpack archives, install dependencies, or run installer scripts. Profile artifact URL and digest remain metadata until a separately reviewed installer is implemented.

## Authenticated API

All routes below require the SUS control Bearer token:

- `POST /api/instances/{id}/start`
- `POST /api/instances/{id}/stop`
- `GET /api/instances/{id}/runtime`

The runtime returns process-level status and bounded log output from the supervisor. A process being alive is not proof that the game server is ready to accept clients. At startup, the runtime waits for the profile's readiness probe before recording `running`. The readiness wait does not hold the manager lock: a concurrent stop or SUS shutdown cancels the probe context and stops the process immediately rather than waiting for the full startup timeout:

- `process` confirms that the child process is alive.
- `http` sends GET to `http://<address><path>` and accepts only 2xx responses.
- `tcp` attempts a connection to the configured `host:port`.

HTTP/TCP addresses must include an explicit host and valid port. Startup timeout is bounded by the profile's 1–300 second timeout.

## Lifecycle and recovery

The manager only stops processes it started in the current SUS process. It never signals PIDs recovered from disk. After a SUS restart, records marked `recovery_required` must be explicitly started or stopped; no stale process is automatically attached.

The current implementation updates observed state when start/stop operations complete. Unexpected process exits are monitored while the SUS process remains alive. If an instance still desires `running` but its child exits, SUS records `crashed` with the process error or exit code. An intentional stop is not classified as a crash. The runtime rechecks the same readiness condition every 10 seconds while desired state remains `running`. A failed probe changes `running` to `unhealthy`; a later successful probe restores `running`. An exited child changes the state to `crashed`. These checks do not restart processes automatically; crash-loop limits, restart policy, and Android boot integration remain future work. The process registry is in memory and does not survive SUS restart. When SUS shuts down, the runtime manager first rejects new starts, then stops every process it owns in stable instance-ID order and reports any stop failures. This applies to both signal-driven graceful shutdown and an unexpected HTTP-server exit. It never attaches to or signals recovered PIDs.

## Android startup diagnostics

At startup, SUS logs its Go OS/architecture, Go version, and mapped Android ABI (`arm64-v8a`, `armeabi-v7a`, `x86`, or `x86_64`). It also performs a temporary create/close/delete check in `SUS_DATA_DIR` before opening persistent stores. If the directory is not writable, startup stops with a message recommending a Termux-private writable path instead of failing later during state persistence.

## Android limitations

The runtime uses Go's standard `os/exec` process model. Successful cross-compilation does not prove that every engine executable or Android device environment supports process launching, signals, filesystem permissions, or long-running background operation. Android/Termux device testing is still required.


`Manager.Close` is idempotent with respect to process ownership: it marks the manager closed, drains the current process set, and rejects later start requests. Callers should still treat reported stop errors as an unsuccessful clean shutdown and inspect the instance's persisted state and logs.
