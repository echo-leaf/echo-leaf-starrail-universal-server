# Roadmap

## Foundation
- [x] Go HTTP service scaffold.
- [x] Health and version metadata endpoints.
- [x] Generic JSON-backed profile storage.
- [x] Android / Termux setup guide.
- [x] Evidence-based compatibility status policy.
- [x] Schema-versioned version manifest and validation.
- [x] Version API reads from the manifest instead of hardcoded records.
- [x] Initial unit and API test coverage.
- [x] Pluggable adapter registry contract.
- [x] Generic player profile model for characters, equipment, and inventory.
- [x] Explicit player profile schema v1 to v2 migration and validation tests.
- [x] GitHub Actions workflow for formatting, vet, and tests.

## Next engineering stages
- [ ] Integrate typed player profiles with the HTTP API and persistent store.
- [ ] Add schema-versioned store envelope and backup-before-migration behavior.
- [ ] Add structured logging and graceful shutdown.
- [ ] Add authentication before any non-loopback deployment.
- [ ] Add a generic deterministic turn-based simulation test module, independent of proprietary game logic.
- [ ] Add integration fixtures for explicitly authorized test clients.
- [ ] Verify CI results and fix any build/test failures.

## Compatibility gate
A version can only be marked `tested` after a named client build passes repeatable integration tests. Until then it must remain `unsupported` or `experimental`.
