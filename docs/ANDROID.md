# Android / Termux setup

This guide targets native Termux on Android without root. CI publishes separate Android ABI builds; this broadens build coverage but does not guarantee execution on every Android device or compatibility with any game client.

## 1. Install the toolchain

In Termux:

    pkg update
    pkg install golang git

Use the current Go package available from your configured Termux repositories. The repository CI currently tests Go 1.26 and 1.27.

If package configuration asks how to handle a modified configuration file, do not blindly overwrite it. Keep a backup and choose deliberately based on whether you customized that file.

## 2. Get the project

    git clone https://github.com/echo-leaf/echo-leaf-starrail-universal-server.git
    cd echo-leaf-starrail-universal-server

## 3. Test and run natively inside Termux

    go test ./...
    go vet ./...
    umask 077
    export SUS_CONTROL_TOKEN="$(openssl rand -hex 32)"
    go run ./cmd/server

Open these local endpoints in the phone browser:

- http://127.0.0.1:8787/health
- http://127.0.0.1:8787/api/runtime

The runtime endpoint reports the Go target and conservative Termux/PRoot hints. A Linux result without a PRoot hint is deliberately labeled unknown; it is not proof of native Linux.

## 4. Optional native build

    go build -o sus ./cmd/server
    ./sus

The default data directory is data. Set SUS_DATA_DIR to choose another directory. The default bind address is loopback only (127.0.0.1:8787). `SUS_CONTROL_TOKEN` must be set to a private random value of at least 32 characters before startup; the server refuses to start without it. Keep the token private and never paste its contents into chats.

## 5. CI Android ABI artifacts

The Actions workflow produces separate artifacts named `sus-android-arm64`, `sus-android-armv7`, `sus-android-x86_64`, and `sus-android-x86`. Choose the artifact matching the device/Termux ABI; do not install an x86 build on an ARM phone. These are Android-target binaries, not APKs. They do not include an Android foreground-service wrapper.

Go supports these Android GOOS/GOARCH combinations, and Termux publishes bootstrap architectures including aarch64, arm, i686, and x86_64. Actual execution still requires a matching device ABI and on-device testing.

## 6. Linux ARM64 under PRoot is a different target

A Linux/glibc ARM64 executable built for Debian or Ubuntu inside PRoot is not automatically interchangeable with a native Termux executable. Build and test it inside that Linux userspace, and keep its files separate from the native Termux build.

## 7. Optional Linux ARM64 binary for PRoot

The Go CI workflow builds a separate `sus-linux-arm64` artifact for Linux ARM64 userspaces. To obtain it on a phone:

1. Open the repository's **Actions** tab.
2. Open the latest successful **Go CI** run.
3. Download the `sus-linux-arm64` artifact and extract it inside the ARM64 PRoot distribution.
4. Run:

       chmod +x ./sus-linux-arm64
       ./sus-linux-arm64

This binary is for Linux ARM64 userspaces such as Debian/Ubuntu under PRoot. It is not the native Termux/Android executable. For native Termux, build locally using the steps above.

## 8. PRoot process-lifetime warning

PRoot is not a detached-service host. Keep the PRoot session open while the server process is needed, and stop it with its normal interrupt signal before leaving. Do not build a design that assumes a child process can detach and survive after the PRoot session closes. See the [official proot-distro limitations](https://github.com/termux/proot-distro#limitations).

Native Termux is a separate target: it uses Android's userspace and app sandbox, not a standard glibc Linux distribution. See the [Termux execution environment notes](https://github.com/termux/termux-packages/wiki/Termux-execution-environment).

## 9. Optional managed-engine controls

SUS can supervise an external executable; it does not bundle or validate a game server. Configure these variables before launching SUS:

- `SUS_ENGINE_PATH`: path to the separately obtained executable.
- `SUS_ENGINE_ARGS_JSON`: optional JSON array, for example `["--config","server.toml"]`.
- `SUS_ENGINE_DIR`: optional working directory.
- `SUS_CONTROL_TOKEN`: secret with at least 32 characters. Generate a random value locally and keep it private.

Example in Termux (replace paths and token locally; do not paste your real token into chats):

    export SUS_ENGINE_PATH="$HOME/bin/your-engine"
    export SUS_ENGINE_DIR="$HOME/your-engine-data"
    export SUS_ENGINE_ARGS_JSON='[]'
    export SUS_CONTROL_TOKEN='replace-with-a-long-random-secret'
    ./sus

The profile and control APIs are loopback-only and require an HTTP bearer token. The same token protects all `/api/profiles/*`, `/api/player-profiles/*`, `/api/admin/store/restore`, and `/api/engine/*` routes:

- `GET /api/engine/status`
- `POST /api/engine/start`
- `POST /api/engine/stop`
- `POST /api/engine/restart`

Example status check:

    curl -H "Authorization: Bearer $SUS_CONTROL_TOKEN" http://127.0.0.1:8787/api/engine/status

Do not expose the management API to a LAN or public network. The current build intentionally rejects non-loopback bind addresses. The process manager does not install, patch, or make an engine compatible with a game client.

## 10. End-to-end generic demo engine test

The repository includes a tiny, original HTTP demo process. It is not a game server; it is used to prove that SUS can launch, supervise, inspect, and stop a second process on the phone.

Build both binaries natively inside Termux:

    mkdir -p "$HOME/bin"
    go build -trimpath -o "$HOME/bin/sus-demo-engine" ./cmd/demo-engine
    go build -trimpath -o "$HOME/bin/sus" ./cmd/server

Start SUS with the demo process configured:

    export SUS_ENGINE_PATH="$HOME/bin/sus-demo-engine"
    export SUS_ENGINE_DIR="$HOME"
    export SUS_ENGINE_ARGS_JSON='[]'
    umask 077
    head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$HOME/.sus-control-token"
    export SUS_CONTROL_TOKEN="$(cat "$HOME/.sus-control-token")"
    "$HOME/bin/sus"

In a second Termux session, load the same private token file, then start and inspect the demo engine:

    export SUS_CONTROL_TOKEN="$(cat "$HOME/.sus-control-token")"
    curl -X POST -H "Authorization: Bearer $SUS_CONTROL_TOKEN" http://127.0.0.1:8787/api/engine/start
    curl -H "Authorization: Bearer $SUS_CONTROL_TOKEN" http://127.0.0.1:8787/api/engine/status
    curl http://127.0.0.1:8788/health

Stop it:

    curl -X POST -H "Authorization: Bearer $SUS_CONTROL_TOKEN" http://127.0.0.1:8787/api/engine/stop

Keep the token in your local Termux environment; never paste it into a public issue, screenshot, or chat. The demo engine binds only to loopback.

## 11. What this test proves

Passing these steps proves only that the SUS development server runs on the tested Android runtime and that its local management API works. It does not prove:
- an Android game client can connect;
- any specific game client build is compatible;
- a version-specific adapter exists;
- game resources or protocol behavior are implemented.

Version 5.0 remains unsupported until an exact client build passes repeatable integration tests. CI cross-builds do not establish Android device support or client compatibility.


## 12. Why 'every Android phone' cannot be guaranteed

Android devices differ in CPU ABI, Android API level, memory, storage, vendor process-killing policy, filesystem behavior, and network restrictions. Android 12+ also restricts starting foreground services from the background. A terminal binary cannot guarantee persistent background execution on all vendors. SUS will publish an explicit tested-device matrix rather than claiming universal support.
