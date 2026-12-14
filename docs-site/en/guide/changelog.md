# Changelog

## v2.0.0-beta.7

Restore `/data` as the default Docker mount, migrate legacy data into `current` without deleting originals, preserve prior preview volumes, unify new fnOS data paths, and add same-mount migration/restart checks.

## v2.0.0-beta.6

Guarded legacy migration and offline historical archive import, improved fnOS installation and lifecycle, unified product icons, backup recovery and legacy-upgrade acceptance. Back up before migration; real-device and external-service validation remains pending.

## v2.0.0-beta.5

Pinned pnpm builds, security dependency remediation and developer-signed native fnOS packages for x86_64 and ARM64. Package ID `pichost`, display name PicHost图床, default port 6892. Retain newest Beta and RC per release line. Fresh installation required; real-device and external-provider validation remains pending.

## v2.0.0-beta.2 (development)

Go + SQLite rewrite, embedded Nuxt SPA, separate data format, one scoped token per user, quotas, trash, storage health, encrypted site backups and offline restore, audit, dual-arch Docker/Linux and unsigned fnOS test builds. Gallery and thumbnail performance improvements. Go sources consolidated under server/; legacy code and documentation removed.

Release remains gated by acceptance. [Validation records](https://github.com/O96u/PicHost/blob/v2/packaging/ACCEPTANCE.md). [v1 history](https://github.com/O96u/PicHost/blob/v1/CHANGELOG.md).
