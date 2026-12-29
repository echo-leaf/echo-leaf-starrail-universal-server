# Android Hosting Research — Tutorial Review

Reviewed: 2026-12-30

This document records implementation lessons from public Android-hosting tutorials. These sources are deployment references, not proof of current Star Rail client compatibility.

## Primary reference: LunarCore-on-Android

Repository: https://github.com/kostas214/LunarCore-on-Android

The README describes an unrooted Termux workflow: install packages, fetch a server build, prepare data/resources, run a first-start script, launch from Termux, and stop from the terminal. The repository's scripts were inspected directly.

### What the scripts actually do

- `install.sh` installs `tur-repo`, upgrades Termux packages, and installs MongoDB, OpenJDK 17, wget, curl, rsync and Python.
- It installs Python packages (`blackboxprotobuf`, `requests`).
- It downloads a nightly server archive from the upstream development workflow rather than pinning a release artifact.
- It fetches several JSON data files, clones a separate game-data repository, and moves resource directories into place.
- It invokes a Python hotfix helper and a first-start script.
- `start.sh` changes to the project directory, runs the hotfix helper, then launches the server JAR with Java.
- `update.sh` deletes the existing resources, JAR and data directories before downloading replacements.

### Lessons adopted by SUS

1. A server is often a runtime bundle, not one executable. It can require a language runtime, database, helper tools, resource directories, generated data and ordered startup.
2. Installation, first-start, normal-start, stop and update are separate lifecycle operations and should not be hidden inside one opaque shell command.
3. Dependencies and resource requirements must be checked before launch.
4. Updates must be transactional: snapshot data, stage new binaries/resources separately, validate them, then switch; retain rollback data until health checks pass.
5. The runtime manager needs structured logs, exit status, startup timeout, readiness checks and graceful stop semantics.
6. Online/offline mode and other launch choices belong in a declarative profile, not hard-coded UI assumptions.

### Risks not copied into SUS

- A nightly artifact from a moving development branch is not reproducible. SUS should prefer pinned releases or commit SHAs and record checksums.
- The tutorial's update script deletes live data/resources before proving the replacement is valid. SUS must not do that.
- Installing Python packages without a lockfile and downloading mutable game-data branches makes the environment drift over time.
- A historical client link or tutorial does not prove support for a newer client build.
- The tutorial's dependencies may have changed or become unavailable in current Termux repositories; they must be checked on the target device.
- Third-party server code, data and assets require separate license and authorization review before use.

## General Android hosting references

- Termux execution environment: https://github.com/termux/termux-packages/wiki/Termux-execution-environment
  - Native Termux processes run in Android's app sandbox and use the Android host kernel; this is not a conventional glibc Linux distribution.
- PRoot-Distro: https://github.com/termux/proot-distro
  - PRoot provides a rootless Linux userspace, not a VM or real root environment. The session lifecycle matters.
- Termux server operations example: https://www.iruanp.com/en/posts/2024/run-servers-on-android-termux/
  - Illustrates process sessions and boot integration, but also shows that persistent hosting can involve device-specific settings and elevated/root tweaks. SUS must not assume those are available.
- Android-hosted web server example: https://dev.to/ghoshbishakh/host-your-website-on-an-android-phone-54kg
  - Demonstrates local process hosting and optional public tunneling; network reachability is distinct from process health.

## Revised SUS engine profile design

A future engine profile should describe:

- engine ID, version, source revision, license identifier and source URL;
- supported runtime targets (Android/Termux ABI, Linux/PRoot ABI);
- required runtime tools and minimum versions (for example Java or a database);
- required files/directories and expected checksums;
- ordered preflight, start, readiness and stop steps;
- launch mode and argument array (no implicit shell interpolation);
- data directories and backup/restore policy;
- health check type, timeout and retry policy;
- update channel and immutable artifact identifier;
- exact client platform/build claims and their evidence level.

Profiles must be treated as untrusted configuration: validate paths, never execute downloaded scripts automatically, avoid shell evaluation, and require explicit operator approval before installation or update. A generic script runner is not a safe substitute for a controlled engine adapter.

## Revised validation ladder

1. `profile-validated`: schema, paths, dependency declarations and artifact hashes validate.
2. `runtime-preflight-passed`: required runtimes, ABI, storage and permissions exist on a named device.
3. `engine-started`: process starts and remains alive through the startup window.
4. `engine-ready`: engine-specific health check passes.
5. `client-connected`: an exact, authorized client build connects successfully.
6. `feature-tested`: named features pass repeatable regression checks.

These states are deliberately separate. A process that starts is not necessarily ready; a ready engine is not necessarily compatible with a client.

## Current project boundary

SUS currently has a generic external-process supervisor and loopback bearer-token management API. It does not yet implement multi-dependency orchestration, declarative engine profiles, staged updates, readiness probes or a playable game protocol. Version 5.0 remains unsupported until a named client build passes authorized integration tests.
