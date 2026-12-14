# PicHost

Lightweight self-hosted image hosting: Go + SQLite, Nuxt UI embedded into a single binary. Local disk, S3-compatible storage and Telegram.

Current version: v2.0.0-beta.10 (preview). Legacy migration is supported for known layouts; back up and test on a copy first. Real fnOS upgrades still require device validation. Documentation is maintained at [MuxUI · PicHost](https://muxui.com/projects/pichost). See [v1](https://github.com/O96u/PicHost/tree/v1) for legacy documentation and [cloudflare](https://github.com/O96u/PicHost/tree/cloudflare) for the separate Workers implementation.

Features include drag/paste/batch uploads, original/WebP/smart processing, tags, gallery, trash, thumbnails, per-user quotas and one scoped API token per account, storage migration, image archives, encrypted site backups, domain separation and Referer filtering. Multiple CDN delivery routes, browser latency measurements, origin verification and queued cache purge (native Cloudflare, EdgeOne and Tencent CDN adapters; HTTPS webhooks for others) are available. See the [CDN setup guide](docs/cdn-routes.md).

## Downloads and release channels

| Channel | GitHub Releases | Docker Hub |
| --- | --- | --- |
| Stable | Signed x86_64 / ARM64 FPKs, Linux AMD64 / ARM64 archives, SHA256 checksums | Stable version image |
| Beta / RC | Signed x86_64 / ARM64 FPKs and FPK-SHA256SUMS only | No preview image publication |

Use the direct download links in each [Release](https://github.com/O96u/PicHost/releases). Preview packages are intended for fnOS testing; back up first. Docker users should use stable releases. Existing published images are not removed. Internal Docker, Linux and security validation still runs.

Report issues using the [issue forms](https://github.com/O96u/PicHost/issues/new/choose). Read the documentation, search existing issues, and provide the version, deployment method and problem description. Add environment details, reproduction steps and redacted logs when available. Never include credentials or private URLs.

## Docker

```sh
mkdir -p data
docker compose up -d --build
```

Open http://127.0.0.1:6893 and create an administrator for a fresh install, or sign in with the existing account after migration. Default bind mount `./data:/data`; reuse the original mount, no DATA_DIR variable required. The browser reports startup and migration stages. Docker restores legacy UID/GID 0:0 without recursively changing ownership. Compose retains no-new-privileges and only DAC_OVERRIDE and FOWNER for legacy and earlier preview permissions. Rootless Docker, user namespaces and NFS root-squash still require appropriate storage authorization. Do not use privileged mode or mount the Docker socket. Loopback-only port mapping. Do not expose setup publicly.

Build with Node 22, pnpm 10.34.10 and Go 1.27.5 (install pnpm once with `npm install -g pnpm@10.34.10`): pnpm install --frozen-lockfile, pnpm build, bash packaging/build-linux.sh. Development: go run -mod=readonly -tags nodynamic . in server/, then pnpm dev from the root. Native runtime requires no Node.js.

## fnOS installation

Download the developer-signed FPK for your device architecture (x86_64 or ARM64) from [Releases](https://github.com/O96u/PicHost/releases). In App Center, choose Manual installation, select the package and storage volume, enter administrator username, password, confirmation, port (default 6892), and public registration preference (disabled by default), then open PicHost图床 on the desktop and sign in. Domain separation and CDN routes are optional and configured in the web settings after installation. Native execution requires neither Docker nor Node.js. Back up the original data directory before upgrading. Compatible upgrades retain data, accounts and the selected port. Verify both reverse proxies and HTTPS before upgrading. For domain lockout, back up data and restrict access to a trusted network before running `docker exec pichost pichost clear-domains` (replace the first pichost with your container name).

[Project website & documentation](https://muxui.com/projects/pichost) · [Acceptance](packaging/ACCEPTANCE.md) · [中文](README.md)

GPL-3.0-only

### Settings and backup safety

For a login verification lockout, back up data and restrict public access before running `docker exec pichost pichost reset-login-verification` to restore slider verification while preserving provider credentials. Domain recovery still uses `clear-domains`. Image archives contain images and basic indexes only. Encrypted site restoration targets a new directory, restores images to local storage, and requires rebinding storage and regenerating API tokens. Limits: 100,000 images / 20 GiB per archive, 64 MiB site metadata. Writes may pause during jobs. Remote copies use multipart upload and read-back verification; configure an S3 lifecycle rule for incomplete multipart uploads after unexpected termination. File deletion is permanent; job history is retained.

### Client pre-compression

Disabled by default. Preserve resolution unless a width limit is chosen. Review size and dimension changes before upload. Lossless-first converts only to smaller, verified lossless WebP when the browser supports it; otherwise it retains the original. Metadata may be removed. Server compression takes precedence.

### API token retrieval

One token per account. Newly generated tokens are authenticated by hash and stored with AES-GCM encryption for password-protected retrieval. Only the prefix is shown by default; the revealed value is hidden after 60 seconds. Existing hash-only tokens remain valid but cannot be retrieved; regenerate once if retrieval is needed and update existing clients. Revocation, password changes, account disabling and role changes still invalidate tokens. Encrypted site restoration does not restore sessions or tokens. Keep the original data directory and secret.key safe.
