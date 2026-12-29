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

Open http://127.0.0.1:8787/health in the phone browser.

## 4. Optional native build

    go build -o sus ./cmd/server
    ./sus

The default data directory is data. Set SUS_DATA_DIR to choose another directory. The default bind address is loopback only (127.0.0.1:8787).

## 5. Linux ARM64 under PRoot is a different target

A Linux/glibc ARM64 executable built for Debian or Ubuntu inside PRoot is not automatically interchangeable with a native Termux executable. Build and test it inside that Linux userspace, and keep its files separate from the native Termux build.

## 6. What this test proves

Passing these steps proves only that the SUS development server runs on the tested Android runtime and that its local management API works. It does not prove:
- an Android game client can connect;
- any specific game client build is compatible;
- a version-specific adapter exists;
- game resources or protocol behavior are implemented.

Version 5.0 remains unsupported until an exact client build passes repeatable integration tests.
