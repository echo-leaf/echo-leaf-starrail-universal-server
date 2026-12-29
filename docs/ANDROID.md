# Android / Termux setup

This guide targets native Termux on Android ARM64 without root. It is a runtime smoke-test guide, not proof that any Android game client is compatible.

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
    go run ./cmd/server

Open these local endpoints in the phone browser:

- http://127.0.0.1:8787/health
- http://127.0.0.1:8787/api/runtime

The runtime endpoint reports the Go target and conservative Termux/PRoot hints. A Linux result without a PRoot hint is deliberately labeled unknown; it is not proof of native Linux.

## 4. Optional native build

    go build -o sus ./cmd/server
    ./sus

The default data directory is data. Set SUS_DATA_DIR to choose another directory. The default bind address is loopback only (127.0.0.1:8787).

## 5. Linux ARM64 under PRoot is a different target

A Linux/glibc ARM64 executable built for Debian or Ubuntu inside PRoot is not automatically interchangeable with a native Termux executable. Build and test it inside that Linux userspace, and keep its files separate from the native Termux build.

## 6. Optional Linux ARM64 binary for PRoot

The Go CI workflow builds a separate `sus-linux-arm64` artifact for Linux ARM64 userspaces. To obtain it on a phone:

1. Open the repository's **Actions** tab.
2. Open the latest successful **Go CI** run.
3. Download the `sus-linux-arm64` artifact and extract it inside the ARM64 PRoot distribution.
4. Run:

       chmod +x ./sus-linux-arm64
       ./sus-linux-arm64

This binary is for Linux ARM64 userspaces such as Debian/Ubuntu under PRoot. It is not the native Termux/Android executable. For native Termux, build locally using the steps above.

## 7. PRoot process-lifetime warning

PRoot is not a detached-service host. Keep the PRoot session open while the server process is needed, and stop it with its normal interrupt signal before leaving. Do not build a design that assumes a child process can detach and survive after the PRoot session closes. See the [official proot-distro limitations](https://github.com/termux/proot-distro#limitations).

Native Termux is a separate target: it uses Android's userspace and app sandbox, not a standard glibc Linux distribution. See the [Termux execution environment notes](https://github.com/termux/termux-packages/wiki/Termux-execution-environment).

## 8. What this test proves

Passing these steps proves only that the SUS development server runs on the tested Android runtime and that its local management API works. It does not prove:
- an Android game client can connect;
- any specific game client build is compatible;
- a version-specific adapter exists;
- game resources or protocol behavior are implemented.

Version 5.0 remains unsupported until an exact client build passes repeatable integration tests.
