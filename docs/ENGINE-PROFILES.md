# Engine profiles

Engine profiles are versioned, declarative descriptions of an external engine. They are metadata, not executable plugins.

## Persistence and validation

Profiles are stored under the `engine-profile:` key prefix in the existing durable JSON store. The repository supports create, get, and list operations. Reads validate records again, reject unknown JSON fields, and ensure the stored ID matches the storage key.

Authenticated endpoints expose:
- `GET /api/engine-profiles`
- `POST /api/engine-profiles`
- `GET /api/engine-profiles/{id}`

A profile declares its schema version, stable ID, engine version and license, supported GOOS/GOARCH values, artifact URL/revision/SHA-256 metadata, optional dependencies and relative data paths, launch executable/arguments/working directory, readiness probe, and graceful-stop timeout.

The artifact URL and digest are metadata only. SUS does not download artifacts, install dependencies, expand environment variables, invoke a shell, or execute installer scripts. Operators must install the engine themselves beneath:

```text
$SUS_ENGINE_ROOT/<profile-id>/
```

## Runtime integration

When `SUS_ENGINE_ROOT` is configured to an existing directory, the server enables the per-instance runtime manager. An instance can then be started, stopped, and inspected through the authenticated endpoints documented in [INSTANCE-REPOSITORY.md](INSTANCE-REPOSITORY.md).

Before launch, SUS checks that the profile supports the current GOOS/GOARCH, that the executable exists and is executable, and that executable/working-directory paths resolve beneath the profile installation directory. Symlink escapes are rejected.

Readiness supports process, HTTP, and TCP probes. HTTP probes accept only 2xx responses and do not follow redirects. HTTP/TCP targets must be localhost or a loopback IP; arbitrary public network targets are rejected. Startup timeouts and graceful-stop timeouts are bounded.

## Security and compatibility boundary

The runtime launches the configured executable directly with its declared argument vector; it does not invoke a shell. SUS can stop only child processes started by the current SUS process. It never signals a PID loaded from persistent metadata.

A successful profile validation or process readiness check does not establish that an artifact is trustworthy, compatible with a particular device beyond its declared platform, or compatible with any game client. Cross-compilation is not a substitute for real-device testing. No client protocol, proprietary asset support, or game-client compatibility is implied.
