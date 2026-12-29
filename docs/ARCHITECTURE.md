# Architecture and project direction

## Product goal

SUS is an experimental Android hosting/control plane and compatibility evidence framework. It is designed to run on a broad set of Android ABIs and manage an explicitly supplied, independently licensed server engine. SUS itself does not implement the game's network protocol.

These are three independent targets:

1. Game client platform/build: for example, an Android client build or a Windows beta client build.
2. Server runtime platform: for example, native Termux on Android, Linux ARM64 under PRoot, or Windows x64.
3. Protocol/data compatibility: the exact client build, message schema, resources, and server adapter verified together.

A Linux ARM64 server binary does not imply an Android APK. A server running on Android does not imply an Android game client can connect to it.

## Layer boundaries

- Runtime: process lifecycle, configuration, local hosting, storage, logging, diagnostics, and supervised child-process management.
- Engine integration: a narrow adapter around a separately supplied server engine; engine code and licenses remain independently auditable.
- Management API: health, version metadata, diagnostics, and local administration. This API is not the game protocol.
- Domain model: neutral player/save concepts with explicit schema versions and lossless migrations.
- Adapter boundary: one independently testable adapter per supported client build or compatible build family. Each adapter declares its exact client build, revision, capabilities, and data requirements.
- Compatibility harness: repeatable fixtures and integration tests. A version is marked tested only when a named client build passes documented checks.

The generic simulation package is an isolated example/test fixture. It is not a game implementation and must not drive the compatibility roadmap.

## Evidence required for a compatibility claim

Every compatibility record must identify:
- exact client build identifier and platform;
- server adapter name and revision;
- server runtime target;
- resource/data snapshot identifier or hash, when applicable;
- supported capabilities and known limitations;
- repeatable test results and test date.

Do not infer compatibility from a marketing version label, an ARM64 artifact, or a server-only smoke test.

## Android deployment distinction

- Native Termux build: build and run with the Go toolchain installed inside Termux. This is the first target to verify on the user's non-root Android phone.
- Linux ARM64 / glibc build: intended for a compatible Linux userspace such as an ARM64 PRoot distribution. It is not automatically interchangeable with a native Termux binary.
- Android game client: a separate client platform/build target requiring its own compatibility evidence.

## Development priorities

1. Keep the build, CI, storage, and API safe and predictable.
2. Build Android ARM64/ARMv7/x86_64/x86 artifacts and a separate Linux ARM64/PRoot artifact; then verify each on actual devices/runtimes.
3. Finish the adapter lifecycle and compatibility harness before implementing version-specific behavior.
4. Integrate only server engines and adapters whose license and use are explicitly reviewed, and whose client compatibility is supported by public documentation or an explicitly authorized test environment.
5. Do not spend compatibility effort expanding generic combat simulation or speculative game data models.

## Explicit non-goals

SUS does not provide DRM circumvention, anti-cheat bypasses, credential theft, unauthorized access, or copyrighted game assets. Protocol-related implementation must remain within lawful authorization and independently testable boundaries.


## Public research

See [RESEARCH-ANDROID-COMPATIBILITY.md](RESEARCH-ANDROID-COMPATIBILITY.md) for the comparison of maintained and archived public projects, the Android support matrix, and the evidence levels used for compatibility claims.
