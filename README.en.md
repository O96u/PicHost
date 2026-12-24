<p align="center">
  <img src="app/assets/image/logo-light.png" alt="PicHost" width="96" />
</p>

<h1 align="center">PicHost</h1>

<p align="center"><strong>Lightweight personal image hosting</strong> · Simple uploads, clean management</p>

<p align="center">Go + SQLite · Self-hosted / Multi-user / Docker / fnOS / API · Local disk or object storage</p>

<p align="center">
  <a href="https://github.com/O96u/PicHost/releases/latest"><img src="https://img.shields.io/github/v/release/O96u/PicHost?style=flat-square&color=22c55e&label=version" alt="version" /></a>
  <a href="https://github.com/O96u/PicHost/releases/tag/v2.0.7"><img src="https://img.shields.io/badge/FPK-9.0--9.9%20MiB-64748b?style=flat-square&logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0ibm9uZSIgc3Ryb2tlPSJ3aGl0ZSIgc3Ryb2tlLXdpZHRoPSIyIiBzdHJva2UtbGluZWNhcD0icm91bmQiIHN0cm9rZS1saW5lam9pbj0icm91bmQiPjxwYXRoIGQ9Ik0xMiAyIDMgN3YxMGw5IDUgOS01VjdsLTktNVogTTMgN2w5IDUgOS01IE0xMiAxMnYxMCBNNy41IDQuNWw5IDUiLz48L3N2Zz4%3D" alt="FPK size (2.0.7)" /></a>
  <a href="https://github.com/O96u/PicHost/actions/workflows/release.yml"><img src="https://github.com/O96u/PicHost/actions/workflows/release.yml/badge.svg?branch=v2" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Nuxt-4-00DC82?style=flat-square&logo=nuxt.js&logoColor=white" alt="Nuxt 4" />
  <a href="https://hub.docker.com/r/muxui/pichost"><img src="https://img.shields.io/badge/Docker-muxui%2Fpichost-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" /></a>
  <img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" />
</p>

<p align="center">
  <a href="#screenshots">Screenshots</a> ·
  <a href="#features">Features</a> ·
  <a href="#tech-stack">Tech Stack</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="https://github.com/O96u/PicHost/releases">Downloads</a> ·
  <a href="README.md">简体中文</a>
</p>

---

## Screenshots

Previous-version screenshots for reference; the current interface may differ.

| Upload | Gallery |
| :----: | :-----: |
| ![Upload](docs/screenshots/upload.png) | ![Gallery](docs/screenshots/gallery.png) |

| API | Tag management |
| :-: | :------------: |
| ![API](docs/screenshots/api.png) | ![Tags](docs/screenshots/tags.png) |

| Storage | Settings |
| :-----: | :-------: |
| ![Storage](docs/screenshots/storage.png) | ![Settings](docs/screenshots/settings-en.png) |

| First-time setup | Restore from backup |
| :--------------: | :-----------------: |
| ![Setup](docs/screenshots/setup.png) | ![Setup restore](docs/screenshots/setup-restore.png) |

| Activity log |
| :----------: |
| ![Activity log](docs/screenshots/logs.png) |

## Features

- **Lightweight native runtime** — Go + SQLite and embedded static frontend in one executable; no Node.js at runtime. Docker, Linux AMD64 / ARM64 and fnOS.
- **Uploads** — drag, click, Ctrl+V paste and batch upload; original/WebP/smart server processing and optional browser pre-compression; direct, Markdown, HTML and BBCode links.
- **Multi-user permissions** — administrator/user isolation, optional registration, quotas and storage assignment; slider, Turnstile, Cap or optional no-captcha login.
- **Multiple storage backends** — local disk, Cloudflare R2, Alibaba OSS, Tencent COS, Amazon S3, MinIO, custom S3-compatible storage and Telegram; proxy/public redirect, health checks and storage migration.
- **Gallery and tags** — search, filters, grid/list, batch operations, per-user tags, thumbnails, image details, expiration, trash and permanent deletion.
- **Random images** — disabled by default; administrators configure custom paths, allowed/excluded tags and owner scope. URL parameters cannot modify filters. The legacy built-in `/random` is removed; create a rule explicitly.
- **Domains and CDN** — separate management/image domains, Referer protection, multiple HTTPS CDN routes, browser latency and origin checks; native Cloudflare, EdgeOne and Tencent CDN purge, custom webhooks for others. [CDN guide](docs/cdn-routes.md).
- **Backup and recovery** — image/index archives, encrypted site backups, offline restore, storage migration and known legacy layout migration.
- **API and Twikoo** — one revocable token per account, upload-only or own-image management scope; PicGo, PicList, custom HTTP and Twikoo EasyImage `POST /api/index.php`. Newly generated tokens are encrypted for password-protected retrieval.
- **Setup wizard** — first-run administrator setup; signed fnOS packages with installation, port and registration options data-preserving reinstall, and account/access recovery.

## Tech Stack

| Layer | Technologies |
| ----- | ------------ |
| Frontend | [Nuxt 4](https://nuxt.com) · [Nuxt UI 4](https://ui.nuxt.com) · [Vue 3](https://vuejs.org) · [Tailwind CSS 4](https://tailwindcss.com) · TypeScript |
| Backend | [Go](https://go.dev) · net/http · REST API |
| Data | SQLite (modernc.org/sqlite) · `pichost-v2.db` |
| Images | [gen2brain/webp](https://github.com/gen2brain/webp) · Go image |
| Storage | Local disk · [AWS SDK for Go v2](https://aws.amazon.com/sdk-for-go/) · S3-compatible services · Telegram |
| i18n | [@nuxtjs/i18n](https://i18n.nuxtjs.org) (zh-CN / English) |
| Quality & docs | Go tests / race · Node.js tests · Playwright |
| Deploy | Docker · Linux AMD64 / ARM64 · fnOS FPK |

## Quick Start

### 1. Docker

```bash
mkdir -p data
docker run -d \
  --name pichost \
  -p 6892:6892 \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  --security-opt no-new-privileges:true \
  --cap-drop ALL --cap-add DAC_OVERRIDE --cap-add FOWNER \
  muxui/pichost:latest
```

Open `http://<host>:6892` and complete the administrator setup. Do not expose setup publicly; bind `127.0.0.1:6892:6892` for local-only access.

### 2. Docker Compose

Create `docker-compose.yml`:

```yaml
services:
  pichost:
    image: muxui/pichost:latest
    container_name: pichost
    ports:
      - "6892:6892"
    volumes:
      - ./data:/data
    restart: unless-stopped
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    cap_add:
      - DAC_OVERRIDE
      - FOWNER
```

```bash
mkdir -p data
docker compose up -d
```

Open `http://<host>:6892`. Upgrade with `docker compose pull && docker compose up -d`, retaining the existing `/data` mount. See [Docker Hub](https://hub.docker.com/r/muxui/pichost/tags) for image tags.

### 3. fnOS · Manual download

Developer-signed packages for stable 2.0.7. See [Releases](https://github.com/O96u/PicHost/releases/latest) for newer versions.

| Architecture | Size | Download |
| --- | ---: | --- |
| x86_64 | 9.9 MiB | [Download](https://github.com/O96u/PicHost/releases/download/v2.0.7/pichost_2.0.7_x86_64.fpk) |
| ARM64 | 9.0 MiB | [Download](https://github.com/O96u/PicHost/releases/download/v2.0.7/pichost_2.0.7_arm64.fpk) |

[SHA256 checksums](https://github.com/O96u/PicHost/releases/download/v2.0.7/FPK-SHA256SUMS)

In App Center, choose Manual installation, select the package and storage volume, and complete administrator, port (default 6892) and registration settings.

### 4. fnOS · App Store

Open fnOS App Center, search for **PicHost图床 (PicHost)** and install if listed for your device. Otherwise use the manual FPK installation above. Store availability and versions depend on the actual App Center listing.

### fnOS runtime settings and access recovery

With 2.0.6 or newer, open PicHost's runtime settings/configuration in fnOS App Center. Select a recovery action and save/restart; recovery keeps the existing port and does not delete images or other users.

| Action | Effect |
| --- | --- |
| None (default) | Save the port without recovery |
| Reset initial administrator password | Recover only user ID 1 if still an administrator; preserve the username |
| Restore slider verification | Restore the default slider and retain provider credentials |
| Clear domain and CDN configuration | Clear saved site/image domains, separation, CDN routes, purge configuration and pending purge tasks |

Back up data and disable public forwarding and reverse proxies before password recovery. Select the password recovery action and save. The temporary recovery password is `123456` for 15 minutes. Connect directly to the NAS's private IPv4 address and service port, use the existing username, complete login verification and set a new password of at least 8 characters before obtaining a normal session. Existing sessions and API tokens are revoked; regenerate tokens and update clients. If domain separation or login verification blocks direct access, first perform the relevant recovery action separately. Recovery fails if ID 1 is missing or no longer an administrator; it never creates a user. This is not a default installation password.

To repeat the same action, save None first and select the action again. Web account settings still support password-verified username and password changes. The FPK listens on IPv4 (TCP4) only; IPv6 clients may use a proxy with IPv4 upstream. Docker and standalone Linux listener behavior is unchanged. See [Deployment and backup](packaging/README.md).

### Native Linux (optional)

| Architecture | Download |
| --- | --- |
| AMD64 | [Download](https://github.com/O96u/PicHost/releases/download/v2.0.7/pichost-2.0.7-linux-amd64.tar.gz) |
| ARM64 | [Download](https://github.com/O96u/PicHost/releases/download/v2.0.7/pichost-2.0.7-linux-arm64.tar.gz) |

[SHA256 checksums](https://github.com/O96u/PicHost/releases/download/v2.0.7/SHA256SUMS). Extract and run:

```bash
DATA_DIR=./data PORT=6892 ./pichost
```

### Release channels

Stable releases provide Docker, signed FPKs and native Linux archives. Beta / RC releases provide only signed FPKs and checksums, with no Docker updates. Package sizes refer to actual 2.0.7 release assets and may change in subsequent versions.

## Upgrade and data safety

- **Docker/native v1 upgrade** — stop the old service and back up the full original directory. Known v1 layouts can be converted at startup into a separate `current/` directory, preserving the original data. On failure, inspect logs rather than deleting the database or initializing again.
- **fnOS v1 upgrade** — do not overwrite the old FPK directly. Back up and verify migration and reinstall in a test environment; real-device upgrade validation remains outstanding.
- **Backups** — image archives are not full-site backups. Restore encrypted site backups offline into a new directory; images are restored locally and remote storage and tokens need reconfiguration. Keep the database and `secret.key` when backing up the full data directory.
- **API tokens** — legacy hash-only tokens remain valid but cannot be retrieved. Regenerate once to enable password-protected retrieval; the old token stops working. API uploads never require manual confirmation.
- **Pre-compression** — disabled by default. The development branch supports original resolution, a selectable maximum width, original fallback when compression does not save space, and verified lossless-first mode. Conversion may remove metadata. Browser upload review follows the current implementation when enabled; API uploads are unaffected.

See [CDN configuration](docs/cdn-routes.md), [deployment and backups](packaging/README.md), and [acceptance](packaging/ACCEPTANCE.md).

## Local development

Windows (PowerShell): Node.js 22, pnpm 10.34.10, Go 1.27.5.

Install dependencies from the project root:

```powershell
npm.cmd install -g pnpm@10.34.10
pnpm.cmd install --frozen-lockfile
```

Terminal 1: start the Go backend (6892).

```powershell
cd server
go run -mod=readonly -tags nodynamic .
```

Terminal 2: start the frontend from the project root.

```powershell
pnpm.cmd dev
```

Open `http://127.0.0.1:3000` to develop and debug.

Before committing, run `pnpm.cmd lint`, `pnpm.cmd typecheck`, `pnpm.cmd test`, and `go test -mod=readonly -tags nodynamic ./...` in the `server` directory.

## Branches

| Branch | Notes |
| ------ | ----- |
| [**v2**](https://github.com/O96u/PicHost/tree/v2) | Default Go + SQLite branch: Docker / Linux / fnOS |
| [**v1**](https://github.com/O96u/PicHost/tree/v1) | Historical Node.js version and documentation |
| [**cloudflare**](https://github.com/O96u/PicHost/tree/cloudflare) | Separate Cloudflare Workers / R2 implementation |

## License

[GPL-3.0-only](LICENSE)

