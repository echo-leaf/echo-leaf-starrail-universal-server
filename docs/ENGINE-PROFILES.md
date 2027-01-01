# Engine profiles

Engine profiles are versioned, declarative descriptions of an external engine. They are metadata, not executable plugins.

## Persistence and validation

The `internal/engineprofile` package validates a profile before storing it under the `engine-profile:` key prefix in the existing durable JSON store. The repository supports create, get, and list operations. Reads validate the record again, reject unknown JSON fields, and ensure that the ID in the record matches its storage key.

The repository does not download artifacts, install dependencies, expand environment variables, invoke a shell, or execute the configured launch command. Authenticated HTTP endpoints expose create, get, and list operations under `/api/engine-profiles`. An HTTPS artifact URL and SHA-256 digest are metadata only; a future installer must independently enforce operator approval, digest verification, safe extraction, and destination confinement.

A single repository instance should be shared by callers in one SUS process. The underlying store does not offer cross-process compare-and-swap or transactions.

## Profile fields

A profile describes:
- schema version and stable ID;
- engine version and license;
- supported GOOS/GOARCH targets;
- artifact URL, immutable revision, and SHA-256 digest;
- declared dependencies and relative data paths;
- executable, arguments, and working directory;
- readiness probe kind and timeout;
- graceful-stop timeout.

Only Android/Linux and the currently enumerated architecture values are accepted by the v1 validator. Launch executable, working-directory, required, and data paths must be relative to the installed profile root and are checked for traversal; absolute executable paths are rejected at profile creation rather than deferred until runtime. Readiness is limited to process, HTTP, or TCP; arbitrary shell-based checks are not accepted.

## Current boundary

This layer provides validated durable metadata only. It does not establish that an artifact is trustworthy, compatible with a specific device, safe to run, or compatible with any game client. Instance creation through the production server now requires an existing engine profile ID. Per-instance process management, artifact installation, runtime readiness probes, and end-to-end client compatibility remain separate work.
