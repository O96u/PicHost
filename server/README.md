# Go server

Go 1.27.5 build baseline; use the locked go.mod/go.sum and nodynamic tag. All API, persistence, image processing, storage and jobs are in this directory. Nuxt builds a static SPA which packaging embeds in web/. The placeholder index is for API-only development.

```sh
go mod download
go test -mod=readonly -race -tags nodynamic ./...
go run -mod=readonly -tags nodynamic .
```

Default DATA_DIR is ./data; known legacy layouts migrate to its current child, retaining originals. The active database and secret.key must be preserved together. SQLite is single-process. Original/WebP/smart processing supports still JPEG/PNG; other formats are retained, SVG restricted, ICO PNG-backed. Storage credentials encrypted, sessions/tokens hashed; one scoped token per account. Missing Referer allowed; proxy trust requires explicit CIDRs. Image archives and encrypted site backups differ; full restore is offline to a new directory and excludes sessions/tokens. See [configuration](../docs-site/en/guide/configuration.md), [storage](../docs-site/en/guide/storage.md), [API](../docs-site/en/guide/api.md), and [acceptance evidence](../packaging/ACCEPTANCE.md). Real cloud providers and fnOS device verification remain pending. No production release yet.
