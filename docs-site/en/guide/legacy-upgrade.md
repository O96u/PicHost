# Upgrade from an older release

Legacy migration is available as a preview starting with beta.6; real fnOS upgrades still require device validation. Back up the entire old data directory and stop the legacy service first. Never run both versions against the same data.

## Docker

Keep the original host directory mounted at `/data` without adding any environment variables. The service detects the legacy database and migrates into `/data/current`, retaining the original database and files. The browser shows actual startup and migration stages and reloads after completion. On failure, it remains on a status page instead of opening a fresh setup. The non-root UID/GID 10001 requires read access to the source and write access to the mount. Back up and grant access explicitly; the service never changes ownership of legacy data. If upgrading a prior preview using a separate volume, remount that same volume at `/data`, not a new empty volume. For a read-only legacy mount, use `LEGACY_DATA_DIR=/legacy` and a writable destination at `/data`. Conflicts are not overwritten.

## fnOS

The upgrade callback detects pichost.db in the package-private directory or its data child, after the old service is stopped. Unrecognized external Docker volumes require explicit offline migration; the package will not search the NAS or take over an old container. Real device layout and lifecycle still require verification.

## Offline commands

```sh
./pichost migrate-legacy /path/to/old-data /path/to/new-data
./pichost import-legacy /path/to/old.phost.tar.gz /path/to/new-data
```

Use one command with a nonexistent destination and writable parent. Then set DATA_DIR to that destination. Supports the v1.4.5 schema and format-1 site archives. Archive imports restore images locally and do not import old API tokens or remote storage configurations. The historical archive may contain sensitive data. Browser upload import is not implemented.

## Verification and rollback

Local files are copied and verified, account password compatibility and old links are retained, and successful legacy logins rehash passwords. Direct migration preserves personal tokens with upload-only scope; sessions, global tokens and automatic retention are not migrated. Remote configuration/references need live provider verification. The protected legacy snapshot and report are under backups/legacy/. The destination is published only after validation; the source remains intact. To roll back, stop the new service and use the original version with the original directory. New writes are not synchronized backwards.

In-place migration restores dual-domain isolation when two distinct legacy origins were configured. Verify both HTTPS proxy routes before upgrading; see [domain recovery](./domain-separation.md) for a lockout. Existing migrated previews are not silently changed. Archive imports do not enable isolation automatically.
