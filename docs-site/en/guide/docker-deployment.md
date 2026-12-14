# Docker deployment

Use Docker Compose on a NAS or Linux host. Back up legacy data and follow the [upgrade guide](./legacy-upgrade.md); keep the original mount.

## 1. Start

```sh
git clone https://github.com/O96u/PicHost.git
cd PicHost
test -d data || sudo install -d -m 0750 -o 10001 -g 10001 data
docker compose up -d --build
```

The repository Compose maps host loopback port 6893 to container port 6892, persists data through `./data:/data` (reuse the original mount when upgrading), and runs with UID/GID 10001. Grant permissions before using bind mounts.

## 2. Setup

Open http://127.0.0.1:6893 and create the administrator only for a new installation. Existing databases are detected automatically; the browser shows migration stages and reloads when ready. No DATA_DIR setting is required. Adjust host binding for LAN access only when appropriate. Do not expose an uninitialized instance publicly.

## 3. Maintain

See [Configuration](./configuration.md), [Reverse proxy](./reverse-proxy.md) and [Storage](./storage.md). Back up before upgrades; keep the data volume when recreating containers. View logs with:

```sh
docker compose logs -f pichost
```
