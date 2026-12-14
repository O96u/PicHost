# PicHost v2

Lightweight self-hosted image hosting: Go + SQLite, Nuxt UI embedded into a single binary. Local disk, S3-compatible storage and Telegram.

Main is v2.0.0-beta.5, not a production release. **Fresh installation required.** No direct upgrade from v1 databases or backups. See [v1](https://github.com/O96u/PicHost/tree/v1) for legacy documentation and [cloudflare](https://github.com/O96u/PicHost/tree/cloudflare) for the separate Workers implementation.

Features include drag/paste/batch uploads, original/WebP/smart processing, tags, gallery, trash, thumbnails, per-user quotas and one scoped API token per account, storage migration, image archives, encrypted site backups, domain separation and Referer filtering.

```sh
docker compose up -d --build
```

Open http://127.0.0.1:6893 and create an administrator. Isolated volume pichost-v2, UID/GID 10001, loopback-only port mapping. Do not expose setup publicly.

Build with Node 22, pnpm 10.34.10 and Go 1.27.5 (install pnpm once with `npm install -g pnpm@10.34.10`): pnpm install --frozen-lockfile, pnpm build, bash packaging/build-linux.sh. Development: go run -mod=readonly -tags nodynamic . in server/, then pnpm dev from the root. Native runtime requires no Node.js.

fnOS: native **PicHost图床**, registered package `pichost`, default port 6892 (configurable at installation; initialize the administrator in the web setup). v2 upgrades retain data and port; uninstall defaults to keeping data. Public x86_64 / ARM64 FPKs require developer signing; unsigned packages are for internal testing only. Back up, stop and uninstall v1 before fresh installation (same package ID, incompatible database); v2 uses `TRIM_PKGVAR/data-v2`. See [packaging and signing](packaging/README.md).

[Quick start](docs-site/en/guide/getting-started.md) · [Configuration](docs-site/en/guide/configuration.md) · [API](docs-site/en/guide/api.md) · [Storage](docs-site/en/guide/storage.md) · [Development](docs-site/en/guide/local-dev.md) · [Acceptance](packaging/ACCEPTANCE.md) · [中文](README.md)

GPL-3.0-only
