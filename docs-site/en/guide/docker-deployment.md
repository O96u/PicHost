# Docker deployment

Use Docker Compose on a NAS or Linux host. Back up legacy data and follow the [upgrade guide](./legacy-upgrade.md); use a dedicated destination volume.

## 1. Start

```sh
git clone https://github.com/O96u/PicHost.git
cd PicHost
mkdir -p data
sudo chown 10001:10001 data  # new empty directory only
docker compose up -d --build
```

The repository Compose maps host loopback port 6893 to container port 6892, persists data through `./data:/data` (reuse the original mount when upgrading), and runs with UID/GID 10001. Grant permissions before using bind mounts.

## 2. Setup

Open http://127.0.0.1:6893 and create the administrator. Adjust host binding for LAN access only when appropriate. Do not expose an uninitialized instance publicly.

## 3. Maintain

See [Configuration](./configuration.md), [Reverse proxy](./reverse-proxy.md) and [Storage](./storage.md). Back up before upgrades; keep the data volume when recreating containers. View logs with:

```sh
docker compose logs -f pichost
```
