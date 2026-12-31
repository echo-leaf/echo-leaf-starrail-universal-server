# Per-instance runtime

The `internal/instanceruntime` package provides an in-process registry of independent engine processes. Each instance receives its own `supervisor.Manager`; the existing single-engine supervisor remains unchanged.

## Configuration

Set `SUS_ENGINE_ROOT` to an existing directory. Each installed engine profile must have a directory at:

```text
$SUS_ENGINE_ROOT/<engine-profile-id>/
```

The configured executable and optional working directory are resolved relative to that profile directory. The runtime resolves symlinks and rejects executable or working-directory paths that escape the installation root. Absolute executable paths are rejected by the instance runtime even though profile metadata can represent them.

The engine must already be installed. This feature does not download artifacts, unpack archives, install dependencies, or run installer scripts. Profile artifact URL and digest remain metadata until a separately reviewed installer is implemented.

## Authenticated API

All routes below require the SUS control Bearer token:

- `POST /api/instances/{id}/start`
- `POST /api/instances/{id}/stop`
- `GET /api/instances/{id}/runtime`

The runtime returns process-level status and bounded log output from the supervisor. A process being alive is not proof that the game server is ready to accept clients. HTTP/TCP/process readiness probes are the next layer.

## Lifecycle and recovery

The manager only stops processes it started in the current SUS process. It never signals PIDs recovered from disk. After a SUS restart, records marked `recovery_required` must be explicitly started or stopped; no stale process is automatically attached.

The current implementation updates observed state when start/stop operations complete. Unexpected process exits are monitored while the SUS process remains alive. If an instance still desires `running` but its child exits, SUS records `crashed` with the process error or exit code. An intentional stop is not classified as a crash. This monitor does not restart processes automatically. Continuous post-start health monitoring and automatic restart policy are not yet implemented. The process registry is in memory and does not survive SUS restart.

## Android limitations

The runtime uses Go's standard `os/exec` process model. Successful cross-compilation does not prove that every engine executable or Android device environment supports process launching, signals, filesystem permissions, or long-running background operation. Android/Termux device testing is still required.
