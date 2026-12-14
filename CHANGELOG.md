# Changelog

## v2.0.0-beta.6

- Add guarded migration from v1.4.5 and offline historical archive import, preserving the source and legacy image links.
- Improve native fnOS installation wizard, configuration, upgrade and uninstall retention.
- Add exact-commit legacy upgrade, sustained load and backup recovery validation; unify product and documentation icons.
- Preview only; back up before migration. Real fnOS and external-provider/client validation remains pending.

[Release notes](docs/releases/v2.0.0-beta.6.md)

## v2.0.0-beta.5

- Adopt pnpm 10.34.10 and the verified VitePress dependency lock; retain strict security gates.
- Native fnOS packages for x86_64 and ARM64, signed with developer credentials; package ID pichost, display name PicHost图床, port 6892.
- Validate ELF, payload digest, package metadata and package-user permissions; retain only the latest Beta and RC per release line.
- Fresh v2 installation required. Actual fnOS installation and external provider/client tests remain pending.

[Release notes](docs/releases/v2.0.0-beta.5.md)

## v2.0.0-beta.2 (development)

- Go + SQLite backend and embedded Nuxt SPA; fresh installation only.
- Scoped single-token access, user quotas, storage health, trash and image processing.
- Image archives, encrypted site backups, offline restore, migration and maintenance.
- Performance benchmarks, multi-architecture build and unsigned fnOS acceptance.
- Consolidate Go sources under server/ and replace v1-only documentation.

[Acceptance records](packaging/ACCEPTANCE.md) · [v1 history](https://github.com/O96u/PicHost/blob/v1/CHANGELOG.md)
