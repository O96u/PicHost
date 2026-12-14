# Storage and backups

Local disk, S3-compatible templates (R2/COS/OSS/etc.) and Telegram. Admins add, test and select a default backend; users may be bound to a backend. Real MinIO tests passed; other live providers remain pending. Telegram uses bot token/chat ID and proxy delivery.

The default mount is `/data`; in-place legacy migration uses the `current/` child. The active data directory contains pichost-v2.db, secret.key, images/, thumbnails/, backups/ and staging/. Protect the whole directory and encryption key. Image keys use images/YYYY/MM/random.extension; tags do not change paths. No silent local fallback.

## Image archives

.phost.tar.gz contains active images and index with checksums, not full accounts/settings/trash. Restore to local with matching existing usernames; skip conflicts or restricted overwrite of same-owner, same-format local images. Limit 20 GiB / 100000 images. Migration verifies per image before committing; cancellation does not undo completed items. Retained copies can be audited and cleaned.

## Encrypted full-site backup

Export includes password hashes, settings, backend credentials, tags and originals including trash, but not sessions/API tokens. Password is 12–256 bytes and not stored. Keep a separate copy.

Stop the destination service and choose a nonexistent directory:

```sh
./pichost restore-site /path/to/archive /path/to/new-data
```

Provide password on stdin. All images restore to local, default backend becomes local, user storage bindings are cleared and scheduled backups disabled. Switch DATA_DIR only after success, sign in again and regenerate tokens. No live replacement or v1 restore.

## Maintenance

Scheduled image archives, database checks, storage audit, orphan quarantine and retained-copy cleanup. No automatic unknown-orphan deletion or remote unindexed enumeration. Encrypted archives may be copied to S3 manually; schedules do not store backup passwords.
