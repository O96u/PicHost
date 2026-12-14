# v2 beta.2 acceptance

Feature freeze: no v1 database upgrade; no new navigation or multi-token feature.

- Standard CI: typecheck/lint/SPA generation, Go tests (race), Docker smoke.
- Acceptance: native AMD64 and ARM64 (separate runners); Chromium browser setup and upload, gallery, trash API, settings, token and mobile screenshots; benchmarks with 10k/100k **index-only** fixtures (not 100k physical images), single/ten-file backend processing, parallel original and cached-thumbnail requests, WebP encoding; actual isolated MinIO test and mocked Telegram API; Go/npm vulnerability scan.
- Compare v1/v2 from pinned v1 source and candidate on the same runner: fresh containers, same 10 PNG originals, 100 downloads with eight workers, process RSS/HWM and Docker stats. This is a short synthetic workload, not NAS-specific performance or sustained-load testing. No cross-run CPU comparisons.
- Actual R2, OSS, COS, Telegram and client-app testing requires disposable provider credentials/test channels. The repository does not carry such credentials. MinIO test creates its own random bucket; do not point it at a production account.
- fnOS: build with official fnpack, then test package install, desktop entry, status/start/stop, restart, image access, update and uninstall behavior on disposable fnOS device. Do not use a v1 app ID or data directory. No signed FPK is claimed until generated and inspected.
- Release only after current commit's required CI/acceptance reports are reviewed, vulnerabilities triaged/remediated, and manual device/provider gates completed. No tag/latest changes during beta.2 source work.

Run local benchmarks: cd backend && go test -mod=readonly -tags nodynamic -run '^$' -bench 'Benchmark(Gallery|Upload|ImageDelivery|WebP)$' -benchmem -benchtime=5x.

Artifacts contain test fixtures/reports and screenshots, not user data.

First acceptance found a crash in the legacy WebP WASM runtime under Go 1.27, four reachable dependency advisories, and Playwright's unsupported Ubuntu 26.04 runner. Dependency refresh and Ubuntu 24.04 browser runner are the corrective actions; do not mark them resolved until rerun succeeds.

The first MinIO image pull from Quay returned HTTP 401 before any integration requests were executed. Try the equivalent Docker Hub image; the real integration remains unverified until that job passes.

Chromium reached setup, actual upload, gallery and trash operations on the first supported runner, but timed out on a later page. Source review found /api SPA navigation intercepted by the Go API prefix handler; explicitly serve that page and its trailing-slash variant, while unknown API subpaths still return JSON 404. Added direct navigation test and explicit route logging to the browser test.
