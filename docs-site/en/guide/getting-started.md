# Quick start

Fresh installation only. Do not mount a v1 data directory or restore a v1 archive.

```sh
docker compose up -d --build
```

Open http://127.0.0.1:6893 and create an administrator. Container port 6892, data /data-v2, UID/GID 10001. Grant bind-mount permissions before launch. Loopback-only by default; configure LAN access or HTTPS after setup. The legacy latest image is not v2.

Native Linux: see [Local development](./local-dev.md). fnOS unsigned packages use pichost-v2 and port 6893; real-device/signing validation is pending.

Upload by drag, click or paste; manage tags, trash and search in Gallery. Admins manage users, storage and settings. Generate a personal token on API. Login requires credentials and configured verification. For full-site restore use the offline command described in [Storage](./storage.md), not the setup page.
