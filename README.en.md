<p align="center">
  <img src="app/assets/image/logo-light.png" alt="PicHost" width="96" />
</p>

<h1 align="center">PicHost</h1>

<p align="center"><strong>Lightweight personal image hosting</strong> · Simple uploads, clean management</p>

<p align="center">Go + SQLite · Self-hosted / Multi-user / Docker / fnOS / API · Local disk or object storage</p>

<p align="center">
  <a href="https://github.com/O96u/PicHost/blob/v2/package.json"><img src="https://img.shields.io/github/package-json/v/O96u/PicHost/v2?style=flat-square&color=22c55e" alt="version" /></a>
  <a href="https://github.com/O96u/PicHost/actions/workflows/ci.yml"><img src="https://github.com/O96u/PicHost/actions/workflows/ci.yml/badge.svg?branch=v2" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Nuxt-4-00DC82?style=flat-square&logo=nuxt.js&logoColor=white" alt="Nuxt 4" />
  <a href="https://hub.docker.com/r/muxui/pichost"><img src="https://img.shields.io/badge/Docker-muxui%2Fpichost-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" /></a>
  <img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" />
</p>

<p align="center">
  <a href="https://muxui.com/projects/pichost">Docs</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#features">Features</a> ·
  <a href="#tech-stack">Tech Stack</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="https://github.com/O96u/PicHost/releases">Downloads</a> ·
  <a href="README.md">简体中文</a>
</p>

---

> The `v2` branch is the Go rewrite, version `v2.0.0`. See [Releases](https://github.com/O96u/PicHost/releases) for publication status. Back up and validate on a separate instance before upgrading.

## Screenshots

PicHost includes responsive upload, grid/list gallery, image details, API documentation and administration pages, with English and Simplified Chinese and light/dark themes.

- [Project website and interface overview](https://muxui.com/projects/pichost)
- [User guides](https://muxui.com/projects/pichost#product-setup)

Updated screenshots will be added after stable acceptance. The [v1 screenshots](https://github.com/O96u/PicHost/tree/v1#screenshots) are historical references only.

## Features

- **Lightweight native runtime** — Go + SQLite and embedded static frontend in one executable; no Node.js at runtime. Docker, Linux AMD64 / ARM64 and fnOS.
- **Uploads** — drag, click, Ctrl+V paste and batch upload; original/WebP/smart server processing and optional browser pre-compression; direct, Markdown, HTML and BBCode links.
- **Multi-user permissions** — administrator/user isolation, optional registration, quotas and storage assignment; slider, Turnstile and Cap login verification.
- **Multiple storage backends** — local disk, Cloudflare R2, Alibaba OSS, Tencent COS, Amazon S3, MinIO, custom S3-compatible storage and Telegram; proxy/public redirect, health checks and storage migration.
- **Gallery and tags** — search, filters, grid/list, batch operations, per-user tags, thumbnails, image details, expiration, trash and permanent deletion.
- **Domains and CDN** — separate management/image domains, Referer protection, multiple HTTPS CDN routes, browser latency and origin checks; native Cloudflare, EdgeOne and Tencent CDN purge, custom webhooks for others. [CDN guide](docs/cdn-routes.md).
- **Backup and recovery** — image/index archives, encrypted site backups, offline restore, storage migration and known legacy layout migration.
- **API and Twikoo** — one revocable token per account, upload-only or own-image management scope; PicGo, PicList, custom HTTP and Twikoo EasyImage `POST /api/index.php`. Newly generated tokens are encrypted for password-protected retrieval.
- **Setup wizard** — first-run administrator setup; signed fnOS packages with installation, port and registration options and data-preserving reinstall.

## Tech Stack

| Layer | Technologies |
| ----- | ------------ |
| Frontend | [Nuxt 4](https://nuxt.com) · [Nuxt UI 4](https://ui.nuxt.com) · [Vue 3](https://vuejs.org) · [Tailwind CSS 4](https://tailwindcss.com) · TypeScript |
| Backend | [Go](https://go.dev) · net/http · REST API |
| Data | SQLite (modernc.org/sqlite) · `pichost-v2.db` |
| Images | [gen2brain/webp](https://github.com/gen2brain/webp) · Go image |
| Storage | Local disk · [AWS SDK for Go v2](https://aws.amazon.com/sdk-for-go/) · S3-compatible services · Telegram |
| i18n | [@nuxtjs/i18n](https://i18n.nuxtjs.org) (zh-CN / English) |
| Quality & docs | Go tests / race · Node.js tests · Playwright · [project website](https://muxui.com/projects/pichost) |
| Deploy | Docker · Linux AMD64 / ARM64 · fnOS FPK |

## Quick Start

### Docker

After confirming the stable image is available on [Docker Hub](https://hub.docker.com/r/muxui/pichost/tags), run (example version `v2.0.0`; preserve the existing mount when upgrading):

```bash
mkdir -p data
docker run -d \
  --name pichost \
  -p 127.0.0.1:6892:6892 \
  -v ./data:/data \
  --restart unless-stopped \
  --security-opt no-new-privileges:true \
  --cap-drop ALL --cap-add DAC_OVERRIDE --cap-add FOWNER \
  muxui/pichost:2.0.0
```

Alternatively, build from source:

```bash
git clone -b v2 https://github.com/O96u/PicHost.git
cd PicHost
mkdir -p data
docker compose up -d --build
```

Open `http://127.0.0.1:6892` for the CLI example, or `http://127.0.0.1:6893` for the repository Compose example, and complete setup. The internal port is 6892 and the default persistent mount is `./data:/data`. Explicitly change the host port binding for LAN access; do not expose setup publicly.

When upgrading Docker, reuse the original data mount and port mapping. Do not substitute an empty directory for existing data. [Docker guide](https://muxui.com/projects/pichost#docker).

### fnOS

1. Download the developer-signed FPK for your architecture (x86_64 or ARM64) from [Releases](https://github.com/O96u/PicHost/releases).
2. In App Center, choose Manual installation, select the package and available storage volume.
3. For a fresh install, enter the administrator username, password and confirmation, port (default 6892), and public registration preference (disabled by default).
4. Open PicHost on the desktop. Configure domain separation and CDN in application settings.

[fnOS guide](https://muxui.com/projects/pichost#fnos).

### Native Linux

Download the published stable Linux archive for your architecture from [Releases](https://github.com/O96u/PicHost/releases) and verify SHA256. Extract and run on a trusted network:

```bash
DATA_DIR=./data PORT=6892 ./pichost
```

No Node.js, separate database service or Docker is required at runtime.

### Downloads and release channels

| Channel | GitHub Releases | Docker Hub |
| ------- | --------------- | ---------- |
| Stable | Signed FPKs and native Linux archives for both architectures, SHA256 checksums | Stable version image |
| Beta / RC | Signed FPKs for both architectures, FPK-SHA256SUMS | No new preview images |

New release notes include direct architecture-specific downloads. Historical preview assets are unchanged. Docker `latest` promotion is explicit after stable acceptance; select an actually published image tag.

## Upgrade and data safety

- **Docker/native v1 upgrade** — stop the old service and back up the full original directory. Known v1 layouts can be converted at startup into a separate `current/` directory, preserving the original data. On failure, inspect logs rather than deleting the database or initializing again.
- **fnOS v1 upgrade** — do not overwrite the old FPK directly. Back up and follow the [upgrade guide](https://muxui.com/projects/pichost#upgrade) in a test environment; real-device upgrade validation remains outstanding.
- **Backups** — image archives are not full-site backups. Restore encrypted site backups offline into a new directory; images are restored locally and remote storage and tokens need reconfiguration. Keep the database and `secret.key` when backing up the full data directory.
- **API tokens** — legacy hash-only tokens remain valid but cannot be retrieved. Regenerate once to enable password-protected retrieval; the old token stops working. API uploads never require manual confirmation.
- **Pre-compression** — disabled by default. The development branch supports original resolution, a selectable maximum width, original fallback when compression does not save space, and verified lossless-first mode. Conversion may remove metadata. Browser upload review follows the current implementation when enabled; API uploads are unaffected.

[Upgrade](https://muxui.com/projects/pichost#upgrade) · [Backup](https://muxui.com/projects/pichost#backup) · [API](https://muxui.com/projects/pichost#api) · [Acceptance](packaging/ACCEPTANCE.md).

## Local development

Build baseline: Node.js 22, pnpm 10.34.10, Go 1.27.5.

```bash
npm install -g pnpm@10.34.10
pnpm install --frozen-lockfile
pnpm build
bash packaging/build-linux.sh
```

Native artifacts are written to `dist-v2/`. For development, run `go run -mod=readonly -tags nodynamic .` in `server/` and `pnpm dev` at the root. Run `pnpm lint`, `pnpm typecheck`, `pnpm test` and Go tests before submitting changes.

## Documentation and feedback

**Full user guide** (installation, upgrades, storage, CDN, API and backup): [MuxUI · PicHost](https://muxui.com/projects/pichost).

[Report an issue](https://github.com/O96u/PicHost/issues/new/choose): bug reports require only version, deployment method and problem description. Include environment, reproduction details, redacted logs and screenshots when available. Search existing issues first and never publish credentials.

| Branch | Notes |
| ------ | ----- |
| [**v2**](https://github.com/O96u/PicHost/tree/v2) | Default Go + SQLite branch: Docker / Linux / fnOS |
| [**v1**](https://github.com/O96u/PicHost/tree/v1) | Historical Node.js version and documentation |
| [**cloudflare**](https://github.com/O96u/PicHost/tree/cloudflare) | Separate Cloudflare Workers / R2 implementation |

## License

[GPL-3.0-only](LICENSE)

## Friend links

[LINUX DO](https://linux.do/)
