# PicHost v2 Go development build

Status: alpha implementation, not a production release. Existing main v1 deployment and cloudflare branch are unaffected. Use a separate empty data directory. Never point this development build at a v1 data directory.

## Run locally

From the repository root:

    docker compose -f docker-compose.go.yml up --build

Open http://127.0.0.1:6893. For API-only development: cd backend; go mod tidy; go test ./...; go run .

The frontend is generated as a Nuxt SPA and embedded into the Go binary. The runtime does not need Node.js. Docker runs as a non-root user. The local Go build contains a placeholder frontend until the actual SPA is generated.

## API status

Implemented in Go: health, setup, login/logout/register, slider verification, password change/session revocation, personal token regeneration, local/S3/Telegram image upload (including EasyImage form-token endpoint), public image delivery, listing/search/count/delete, tags and batch tag operations. Basic statistics/settings/logs and local storage overview are partial.

Security design: fresh SQLite schema, separate session cookie, hashed bearer tokens, bounded request body and streaming temp files, bounded rate limit maps, secure cookie on HTTPS, origin checks, ownership checks, SQL parameters, constrained paths, file compensation. Alpha.5 accepts a restricted SVG subset and PNG-backed ICO only. SVG uses CSP sandbox and proxy delivery. The existing slider is not a strong bot defense. Use only a private testing instance.

Alpha.2 adds storage CRUD, per-image backend routing, S3 and Telegram adapters, indexed quota enforcement, a remote deletion retry queue and on-demand JPEG thumbnails. Remote providers need real service testing; no remote-to-local silent fallback. Alpha.4 encrypts storage and verifier secrets with AES-256-GCM using a separate data-directory secret.key. Protect and back up this key separately; it is not exported in image archives. Previously written plaintext may remain in old snapshots or SQLite free pages. Alpha.3 adds a disk thumbnail cache with seven-day expiry, up to 512 MiB / 10,000 entries, plus opt-in hourly retention cleanup (100 images per pass) for images uploaded after policy activation.

Alpha.3 adds authenticated persistent backup jobs, cancellation without releasing the storage lock early, restart interruption status, bounded tar.gz image-and-index archives with SHA-256, local restore with transactional index commit and file rollback, and checksum-verified per-image backend migration with retry. Archive limit 20 GiB and 100,000 images. Existing matching usernames are required; accounts, tags, settings, tokens and storage credentials are excluded. Restore always targets local and skips existing images; overwrite conflicts are rejected. This is NOT full-site disaster recovery. Migration is per-image atomic, not whole-job atomic; retries resume remaining source images. Source copies are retained by default. Cancellation cannot undo already committed images. Process crash recovery and remote orphan cleanup are not complete.

Not implemented: full-site backup/restore, recovery of crash-interrupted file operations, complete settings and UI integration, OpenAPI, multi-platform FPK, v2 publish pipeline, dependency lockfile and full regression tests. Unsupported APIs return 501 rather than fake success. Some frontend screens are not yet usable. Do not replace the stable deployment until all gates pass.

The v1 and v2 databases and backups are not compatible. The v1 branch retains the old code. No release tag or Docker latest publication is performed for this development build.

Alpha.4 adds configurable domain separation, Referer filtering (missing Referer allowed; protected responses not publicly cached; S3 public redirect becomes proxy serving when protection is configured; external public bucket URLs remain outside PicHost's control), Turnstile/Cap verification, upload/login rate policies, upload-only or own-image management tokens, admin user management endpoints, log clearing and hourly log retention (30 days by default). Go upload limit remains 10 MiB maximum. Remote verification has not been tested against real services. User-management and log-retention UI remain to be added; deletion statistics reflect retained logs only. When upgrading from Alpha.3, protect the generated secret.key and preserve it with the data directory. If it is lost, encrypted credentials cannot be recovered. Reverse proxies must overwrite forwarded headers before TRUST_PROXY=true is enabled.
 
Alpha.5: scoped SHA-256 deduplication of final stored bytes (new uploads/restored images, plus bounded local alpha-image backfill; old remote alpha images are not backfilled), seven-day soft-delete trash (physical bytes count toward storage quotas), restore/purge APIs, expiry and display-name metadata, local same-format replacement, white-background thumbnails and content-hash cache keys. Original/WebP/smart compression supports JPEG and still PNG inputs, leaves GIF/WebP/APNG/ICO/SVG in their original format. Optional EXIF removal covers JPEG APP1, PNG eXIf and WebP EXIF; orientation is not normalized and other metadata may remain. SVG supports simple static vector shapes only; external references, style, scripts and active content are rejected. PNG-backed ICO only; BMP-based ICO support is pending. Public external storage URLs and already cached files cannot be revoked by the trash. Current image-only backup excludes trashed items and does not preserve display names or expiry. Full-site backup, crash-safe replacement, remote replacement, and full UI integration remain pending.

The gallery exposes a Trash dialog within the existing navigation; no new top-level navigation. Batch restore and permanent deletion are supported. Existing v1 builds do not show this dialog.
