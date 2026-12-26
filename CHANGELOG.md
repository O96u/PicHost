# Changelog

## v2.0.9

- Align gallery tag rows and bottom actions across cards with different tag counts and lengths (#12).

[Release notes](docs/releases/v2.0.9.md)

## v2.0.8

- Accept high-resolution original raster images without the former 16-megapixel upload policy. Retain bounded full-image validation; skip expensive WebP conversion and thumbnail rendering for images outside the processing budget, preserving the original dimensions and bytes (unless EXIF cleanup is enabled).

- Replace the built-in public `/random` endpoint with administrator-managed custom random image paths (disabled by default on new and upgraded installations). URL query parameters no longer affect random filtering; recreate `/random` explicitly if needed.
- Add fixed tag allow/exclude rules, optional owner scope, independent rule switches, and encrypted site backup support. Excluded tags take priority; deleted rule dependencies suspend the rule until reviewed.

[Release notes](docs/releases/v2.0.8.md)

## v2.0.1

- Fix HTTPS termination with preserved Host and same-origin browser requests, including non-standard ports.
- Separate explicit token authentication on image API mutations from cookie CSRF checks; retain token scopes and ownership.
- Add optional no-captcha mode, localized origin errors and bounded proxy diagnostics.

[Release notes](docs/releases/v2.0.1.md)

## v2.0.0

- Replace the Node.js server with Go + SQLite and an embedded Nuxt UI SPA, delivered as a single native executable.
- Support Docker, native Linux AMD64/ARM64 and developer-signed fnOS FPKs; preserve supported data layouts and legacy source data during migration.
- Add per-user quotas and storage assignment, scoped API tokens with encrypted password-protected retrieval, responsive gallery and image details, trash and expiration, and client/server image compression.
- Support local, S3-compatible and Telegram storage, dual-domain isolation, multiple CDN routes, origin checks and queued cache invalidation.
- Add image archives, encrypted site backups, offline restoration, storage migration and security regression coverage.
- Fix clipboard handling inside dialogs and HTTP fallbacks, simplify issue forms, and restore the original README layout.
- Publish Docker images only for stable releases; Beta/RC public assets are signed FPKs and checksums.

[Release notes](docs/releases/v2.0.0.md)

## v2.0.0-beta.10

- Add configurable CDN delivery aliases, provider presets, browser latency measurements and authenticated origin verification.
- Queue per-URL cache purges with encrypted credentials, per-route retry tracking, native Cloudflare, EdgeOne and Tencent CDN adapters, and HTTPS webhook support.
- Redesign responsive image details, share calendar controls, fix upload preference clipping and unify link copying, settings spacing and backup button sizes.
- Extend fnOS installation with optional user registration, native volume-selection declaration and post-install domain guidance; retain existing configuration on reinstall.
- Expand browser, CDN authorization, cache lifecycle, packaging and migration regression coverage.

[Release notes](docs/releases/v2.0.0-beta.10.md)

## v2.0.0-beta.9

- Harden administrator authorization, cross-account image and tag isolation, and credential revocation at mutation boundaries.
- Restrict storage visibility to authorized upload destinations and the account's historical images.
- Reset private UI state on identity changes and extend desktop/mobile role regression tests.
- Improve site settings, quota semantics, backup package management, transfer verification and retries.

[Release notes](docs/releases/v2.0.0-beta.9.md)

## v2.0.0-beta.8

- Preserve existing Docker mounts and detect new installations versus legacy upgrades automatically; show live startup and migration stages in the browser and block setup on migration failure.
- Reorganize settings by function, scope settings updates to the active section, unify pagination, improve user and trash management, backup controls and storage usage formatting.
- Reuse transparent product logo assets for the browser favicon and native fnOS icons.
- Restore dual-domain isolation during legacy migration, improve reverse proxy origin/cookie handling and protected image cache controls, and add offline domain recovery.
- Retain PicGo and Twikoo/EasyImage upload contracts; expand client and domain regression coverage.
- Retire the separate GitHub Pages documentation site and VitePress dependencies; use https://muxui.com/projects/pichost.

[Release notes](docs/releases/v2.0.0-beta.8.md)

## v2.0.0-beta.7

- Restore the original `/data` Docker mount and default native data directory; migrate legacy data in place into `current` without deleting the source.
- Preserve earlier preview volumes when remapped to `/data`; retain existing fnOS data paths and use the neutral directory layout for new installations.
- Add same-mount migration/restart regression checks and protect nested mount points during uninstall.

[Release notes](docs/releases/v2.0.0-beta.7.md)

## v2.0.0-beta.6

- Add guarded migration from v1.4.5 and offline historical archive import, preserving the source and legacy image links.
- Improve native fnOS installation wizard, configuration, upgrade and uninstall retention.
- Add exact-commit legacy upgrade and backup recovery validation; unify product and documentation icons.
- Preview only; back up before migration. Real fnOS and external-provider/client validation remains pending.

[Release notes](docs/releases/v2.0.0-beta.6.md)

## v2.0.0-beta.5

- Adopt pnpm 10.34.10 and the verified VitePress dependency lock; retain strict security gates.
- Native fnOS packages for x86_64 and ARM64, signed with developer credentials; package ID pichost, display name PicHost图床, port 6892.
- Validate ELF, payload digest, package metadata and package-user permissions; retain only the latest Beta and RC per release line.
- Fresh v2 installation required. Actual fnOS installation and external provider/client tests remain pending.

[Release notes](docs/releases/v2.0.0-beta.5.md)

## v2.0.0-beta.2 (development)

- Go + SQLite backend and embedded Nuxt SPA; fresh installation only.
- Scoped single-token access, user quotas, storage health, trash and image processing.
- Image archives, encrypted site backups, offline restore, migration and maintenance.
- Performance benchmarks, multi-architecture build and unsigned fnOS acceptance.
- Consolidate Go sources under server/ and replace v1-only documentation.

[Acceptance records](packaging/ACCEPTANCE.md) · [v1 history](https://github.com/O96u/PicHost/blob/v1/CHANGELOG.md)
