# Research findings: Android hosting and client compatibility

Last reviewed: 2026-12-30

This document records public project patterns that informed SUS's revised direction. It is an architecture review, not a claim that SUS is a playable game server.

## Findings from public projects

### March7thHoney

Repository: https://github.com/Mar7thDev/March7thHoney

Observed public design:
- Separates protocol definitions, generated code, game server, web server, common/domain code, and tooling.
- Pins the protobuf compiler/runtime versions and generates language bindings during build.
- Keeps protocol definitions version-specific rather than assuming a marketing version is enough.
- Uses resource caches external to the source repository and has explicit resource export/fill/verification workflows.
- Publishes separate runtime artifacts, including Linux ARM64.
- Has resource-independent regression gates and additional resource-backed suites.
- Its protocol guide records that the 5.0 beta schema is based on a specific Windows beta build, and also distinguishes schema work from real-client verification. Its 5.0 notes explicitly say some work has not been checked with a real client.

What SUS should learn:
- A protocol/schema layer must be versioned and generated reproducibly.
- Resource/data snapshots need fingerprints and independent validation.
- Linux ARM64 publishing is a useful deployment target, but is not Android-native support.
- A successful compile or schema generation is not client compatibility evidence.

### hsr-local

Repository: https://github.com/lcxs1/hsr-local

Observed public design:
- Uses exact build identifiers and separate profiles for multiple client builds.
- Documents which client/platform was tested and which features remain incomplete.
- Separates dispatch/SDK HTTP behavior from the UDP/KCP game transport.
- Its README records real-device test results for specific client builds, but the project was archived in November 2026.

What SUS should learn:
- One server process should select one explicit client profile unless multi-profile isolation is designed and tested.
- Transport, dispatch, login, state synchronization, and gameplay should be tracked as separate acceptance areas.
- An archived project is useful evidence, not a maintained upstream to depend on.

### QingqueSR

Repository: https://github.com/threwawaythisaccount/qingque-sr

Observed public design:
- Uses Go and separates command entry point, game server, protobuf package, configuration, and SDK HTTP server.
- Its README describes a deliberately small MOC-simulation scope, not full gameplay.

What SUS should learn:
- Go is a viable implementation language for a modular server and tooling.
- The language choice alone does not supply protocol coverage, resources, or gameplay implementation.

### Himeko Nova SR

Repository: https://github.com/OrihaWeave/Himeko-Nova-SR

Observed public design:
- Separates dispatch and game server processes.
- Documents a specific supported client version and runtime target.
- Describes KCP/UDP transport separately from HTTP dispatch.

What SUS should learn:
- Platform and client version requirements must be explicit.
- Separate services may be justified by actual protocol architecture, but SUS should not split processes without an operational need.

### ppSR public references

Public search surfaced Android-labelled ppSR tutorials for beta 4.2 and 4.5, but their titles/descriptions do not establish 5.0 support or conclusively prove which component is hosted on the phone. A separate historical LunarCore-on-Android repository does document server hosting in Termux. Treat it as an implementation reference requiring current validation, not as proof of ppSR 5.0 compatibility.

### Android-native hosting tutorial found

A community repository, https://github.com/kostas214/LunarCore-on-Android, documents installing a LunarCore server implementation in Termux, starting it locally, and using an offline mode. This is direct evidence that an Android phone can host at least one historical server implementation under Termux. It does not establish support for ppSR 5.0, the current client build, or this user's device. The repository's instructions are historical and must be revalidated before use; do not execute remote install scripts blindly. A separate YouTube search surfaced ppSR Android self-hosting videos for beta 4.2 and 4.5, but no verifiable 5.0 server-host tutorial.

This finding changes task priority: test native Termux ARM64 first, not PRoot first. Use PRoot only as a fallback for a candidate whose dependencies require a conventional Linux userspace. Keep client-on-Android and server-on-Android as separate test records.

## Version-specific public evidence checked on 2026-12-30

A fresh review of public release metadata reinforces that a label such as "5.0" is not a sufficient compatibility key:

- March7thHoney's public releases identify the beta target using exact client build strings `OSBETAWin4.8.51` and `CNBETAWin4.8.51`, while distinguishing the 4.8.0 production package and older beta packages. Its 1.4.3 notes say selected areas were checked on a real client while other fixes remained code-reviewed only; its 1.4.0 notes explicitly state that new 5.0 gameplay/story had not yet been verified on a real client. Source: https://github.com/Mar7thDev/March7thHoney/releases
- The current March7thHoney README describes per-version protocol branches and generated protocol code from a checked-in schema, but its build artifacts are Windows/Linux targets; this is not proof of native Android execution. Source: https://github.com/Mar7thDev/March7thHoney
- The public hsr-local repository is archived and documents profiles for exact older builds (4.7.51, 4.6.54 and 4.7.0), not a 5.0 client. Source: https://github.com/lcxs1/hsr-local

These sources are used only to understand evidence discipline: exact build identity, a separately stated runtime target, and feature-by-feature real-client verification. They are not dependencies or implementation targets for SUS, and this repository will not reproduce their game-specific protocol or client-redirection behavior.

## Official project policy boundary

The published Honkai: Star Rail derivative-work guidance answers its private-server question explicitly: unless miHoYo separately gives written permission, it does not permit users to host or provide private servers, simulate/re-route the product through protocol or channel techniques, or modify/add game components. Reference: https://weibo.com/ttarticle/p/show?id=2309405188656628891698 (also mirrored by https://news.17173.com/content/04192024/103004417.shtml). This is the publisher's stated policy, not a legal opinion. SUS will therefore not implement, integrate, or provide instructions for an unauthorized HSR private server or client redirection. Work can continue on generic Android process hosting, user-owned test services, and independent turn-based simulations that do not impersonate or connect to the HSR client.

The historical LunarCore-on-Android guide also downloads a 2024-era server build and game data and describes modified-client login. It is a useful demonstration of the Termux hosting technique, but it is not an appropriate implementation target for this project and is not evidence of 5.0 support.

## Revised product decision

SUS will not recreate, integrate, or operate an unauthorized Honkai: Star Rail private server. The existing Go project is retained as a generic Android hosting/control plane and compatibility-evidence framework for user-owned, independently authorized services; it is not a game gateway.

The implementation direction is:
1. Prove the native Termux ARM64 path on a real Android 14 device first; retain distinct Android-native and Linux/PRoot binaries for the Go host.
2. Add a safe process supervisor and bearer-token-protected local control API for an explicitly supplied, independently licensed server executable.
3. Record exact client build, client platform, server engine/version, runtime ABI, resource snapshot fingerprint, feature coverage, and test evidence.
4. Keep the engine integration behind a narrow adapter contract. Do not copy third-party code or assets without reviewing its license and obtaining an explicit project decision.
5. Reject unknown client builds and unsupported ABIs rather than silently claiming support.

## Android support policy

"Any Android phone" is not a testable blanket guarantee. SUS will target the Android ABIs supported by Go and commonly used by Termux:
- Android ARM64
- Android ARMv7
- Android x86_64
- Android x86

A CI cross-build proves only that a binary was produced. Device support additionally requires on-device execution tests for Android version, ABI, memory pressure, storage permissions, networking, and background/process lifetime. Android's background-service rules and vendor battery management can stop a long-running process; a terminal process cannot promise daemon-like uptime on every device.

## Compatibility acceptance levels

- `buildable`: CI can compile the target artifact.
- `runtime-smoke-tested`: executable starts on a named device/runtime and management API responds.
- `client-connected`: a named client build completes the documented connection/login test in an authorized environment.
- `feature-tested`: each claimed gameplay/system capability has repeatable tests.
- `supported`: all required suites pass for the exact client build, engine revision, runtime and resource snapshot.

No level implies the next one.

### Android-native hosting tutorial review: LunarCore-on-Android

Repository: https://github.com/kostas214/LunarCore-on-Android

The public guide specifically documents installing and running a LunarCore server from Termux on Android, including an offline mode. This is direct evidence that an Android phone can host at least one historical server implementation under Termux. It is stronger evidence than a tutorial that only shows an Android game client connecting to a remote PC.

Important caveats:
- The guide's installer installs OpenJDK 17 and downloads a nightly LunarCore artifact.
- The current upstream LunarCore README specifies Java 21 as required and recommends Java 25.
- The guide does not establish support for ppSR 5.0 or any current 5.0 client build.
- Nightly artifacts and remote resource snapshots are mutable; pin exact revisions and fingerprints before a reproducible test.
- Do not execute a remote install script blindly; audit each command, dependency, download source, and license first.

Decision update:
1. Prioritize native Termux ARM64 proof on Android 14 before PRoot. PRoot is a fallback only if a candidate engine requires a conventional Linux userspace.
2. Treat LunarCore-on-Android as a research lead and test fixture, not a 5.0 engine or a dependency to vendor blindly.
3. Validate current engine release, Java/runtime requirements, data/resource provenance, license, and exact client build before a trial.
4. SUS's authenticated supervisor API can start, stop, restart, and inspect an operator-supplied executable. This proves process management only, not client compatibility.
5. Keep ppSR 5.0 unsupported until a verifiable 5.0 server build and named client integration evidence are available.
