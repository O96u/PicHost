# PicHost v2

Go single-binary image host with embedded Nuxt UI, local/S3-compatible/Telegram storage. Main is v2.0.0-beta.2 development; not yet a production release.

**Fresh install only.** No in-place v1 database or backup migration. See the [v1 branch](https://github.com/O96u/PicHost/tree/v1) for legacy releases. The Cloudflare branch remains separate.

Build locally: `docker compose up -d --build`. Open http://127.0.0.1:6893. The isolated volume is pichost-v2; container UID/GID is 10001. Do not expose first-run setup publicly. Set explicit trusted proxy CIDRs when using a proxy.

Native Linux: Node 22/npm 11 and Go 1.27.5; run `npm ci && npm run build && bash packaging/build-linux.sh`. AMD64/ARM64 archives and SHA256SUMS appear in dist-v2.

fnOS: build with official fnpack and `bash packaging/build-fpk.sh amd64` (or arm64). Separate app ID and port 6893. Real-device validation and signing are required.

Upload: POST /api/images/upload, Auth-Token header, multipart image/file/files; response items[0].url. Twikoo/EasyImage: POST /api/index.php with image and token. Encrypted site restore is offline only.

[Deployment and API](packaging/README.md) | [Backend notes](backend/README.md) | [中文](README.md)

GPL-3.0-only
