# PicHost

Lightweight self-hosted image hosting: Go + SQLite, Nuxt UI embedded into a single binary. Local disk, S3-compatible storage and Telegram.

Current version: v2.0.0-beta.7 (preview). Legacy migration is supported for known layouts; back up and test on a copy first. Real fnOS upgrades still require device validation. See the [upgrade guide](docs-site/en/guide/legacy-upgrade.md). See [v1](https://github.com/O96u/PicHost/tree/v1) for legacy documentation and [cloudflare](https://github.com/O96u/PicHost/tree/cloudflare) for the separate Workers implementation.

Features include drag/paste/batch uploads, original/WebP/smart processing, tags, gallery, trash, thumbnails, per-user quotas and one scoped API token per account, storage migration, image archives, encrypted site backups, domain separation and Referer filtering.

## Docker

```sh
test -d data || sudo install -d -m 0750 -o 10001 -g 10001 data
docker compose up -d --build
```

Open http://127.0.0.1:6893 and create an administrator for a fresh install, or sign in with the existing account after migration. Default bind mount `./data:/data`; reuse the original mount, no DATA_DIR variable required. The browser reports startup and migration stages. UID/GID 10001, loopback-only port mapping. Do not expose setup publicly.

Build with Node 22, pnpm 10.34.10 and Go 1.27.5 (install pnpm once with `npm install -g pnpm@10.34.10`): pnpm install --frozen-lockfile, pnpm build, bash packaging/build-linux.sh. Development: go run -mod=readonly -tags nodynamic . in server/, then pnpm dev from the root. Native runtime requires no Node.js.

## fnOS installation

Download the developer-signed FPK for your device architecture (x86_64 or ARM64) from [Releases](https://github.com/O96u/PicHost/releases). In App Center, choose Manual installation, select the package and storage volume, enter administrator username, password, confirmation and port (default 6892), then open PicHost图床 on the desktop and sign in. Native execution requires neither Docker nor Node.js. Back up legacy data and follow the [upgrade guide](docs-site/en/guide/legacy-upgrade.md). Compatible upgrades preserve data and the selected port. [fnOS installation guide](docs-site/en/guide/fnos-deployment.md).

[Quick start](docs-site/en/guide/getting-started.md) · [Configuration](docs-site/en/guide/configuration.md) · [API](docs-site/en/guide/api.md) · [Storage](docs-site/en/guide/storage.md) · [Development](docs-site/en/guide/local-dev.md) · [Acceptance](packaging/ACCEPTANCE.md) · [中文](README.md)

GPL-3.0-only
