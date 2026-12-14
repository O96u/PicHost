# fnOS installation

PicHost is a native FPK application running with ordinary application permissions. No Docker, Node.js or separate database service is needed.

## 1. Download

Open [GitHub Releases](https://github.com/O96u/PicHost/releases), choose a developer-signed preview package for your architecture: _x86_64.fpk (Intel/AMD) or _arm64.fpk. Use FPK-SHA256SUMS to verify downloads. Back up and follow the [legacy upgrade guide](./legacy-upgrade.md); migration preview is available from beta.6; real-device upgrades remain unverified.

## 2. Install

In App Center choose Manual installation, select the FPK and installation storage volume, and fill in the wizard:

| Setting | Default or requirement |
| --- | --- |
| Administrator username | admin; 3–32 letters, digits or underscores |
| Password | Custom, 8–256 bytes; no default password |
| Confirm password | Same as password |
| Administration port | 6892; free port from 1024–65535 |

The native program initializes the administrator and stores only the password hash. The database, key, local images and backups are in the application's private storage. Reinstall preserves existing accounts and port.

## 3. Open

Start the application and open PicHost图床 from the desktop. Sign in with the wizard credentials, or visit http://NAS-IP:6892 (replace the port if customized).

## 4. Storage and network

Local storage uses the selected installation volume. Authorize other directories through fnOS and configure supported storage in the application. S3-compatible and Telegram settings are available in the dashboard. Reverse proxy and domains are optional; see [Storage](./storage.md) and [Reverse proxy](./reverse-proxy.md).

## 5. Configure, upgrade and uninstall

Stop the application before changing the port in App Center, then restart. Compatible upgrades retain accounts, database, images and port. Uninstall does not actively remove data by default; explicit deletion is limited to application-owned data, not external storage or historical files. Always back up important data.

> Real-device wizard behavior, signature trust and retention still need verification. This guide describes current development code; previously released preview packages may still require web setup.
