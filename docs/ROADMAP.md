# Roadmap

## Foundation
- [x] Go HTTP service scaffold.
- [x] Health and version metadata endpoints.
- [x] Generic JSON-backed profile storage.
- [x] Android / Termux setup guide.
- [x] Evidence-based compatibility status policy.

## Next engineering stages
- [ ] Add automated unit and API tests.
- [ ] Add schema-versioned manifests and safe data migrations.
- [ ] Add structured logging and graceful shutdown.
- [ ] Add authentication before any non-loopback deployment.
- [ ] Define version adapter interfaces and isolated adapter packages.
- [ ] Build a generic turn-based simulation test module, independent of proprietary game logic.
- [ ] Add integration fixtures for explicitly authorized test clients.

## Compatibility gate
A version can only be marked `tested` after a named client build passes repeatable integration tests. Until then it must remain `unsupported` or `experimental`.
