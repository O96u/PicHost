# Go server

Go 1.27.5 build baseline; use the locked go.mod/go.sum and nodynamic tag. All API, persistence, image processing, storage and jobs are in this directory. Nuxt builds a static SPA which packaging embeds in web/. The placeholder index is for API-only development.

```sh
go mod download
go test -mod=readonly -race -tags nodynamic ./...
go run -mod=readonly -tags nodynamic .
```

Default DATA_DIR is ./data; known legacy layouts migrate to its current child, retaining originals. The active database and secret.key must be preserved together. SQLite is single-process. Original/WebP/smart processing supports still JPEG/PNG; other formats are retained, SVG restricted, ICO PNG-backed. Storage credentials encrypted, sessions/tokens hashed; one scoped token per account. Missing Referer allowed; proxy trust requires explicit CIDRs. Image archives and encrypted site backups differ; full restore is offline to a new directory and excludes sessions/tokens. See [project documentation](https://muxui.com/projects/pichost) and [acceptance evidence](../packaging/ACCEPTANCE.md). Real cloud providers and fnOS device verification remain pending. No production release yet.

## Runtime logging

Runtime and HTTP access logs are written to stderr for Docker and local execution. The FPK sets a private rotating log file (10 MiB per file, three archives). The native FPK launcher always starts the service in IPv4-only mode; Docker and standalone execution retain the existing listening behavior. No listener environment variable is required. They are separate from database activity logs. Restart the process after changing environment variables.

| Variable | Default | Description |
| --- | --- | --- |
| LOG_LEVEL | info | debug, info, warn, error |
| LOG_FORMAT | text | text or json |
| ACCESS_LOG | true | Enable HTTP access logs |
| LOG_HEALTHCHECK | false | Log successful health/startup/CDN probes |
| LOG_STATIC | false | Log successful static asset requests |
| LOG_IMAGE_ACCESS | false | Log successful image and thumbnail requests |

HTTP responses record method, sanitized route, status, duration_ms, bytes and client_ip. Error responses are retained even for quiet routes, unless access logging or their severity is disabled. Legacy dotted paths are categorized conservatively and enabled by either static or image logging. Forwarded client IPs are accepted only through configured TRUSTED_PROXY_CIDRS. Query strings, arbitrary path segments, request bodies and headers are excluded. Configure Docker log rotation separately in the deployment environment. Startup errors and application diagnostics remain independent of access logging.

## Offline administrator recovery

Stop the service and back up the data first. `pichost reset-admin DATA_DIRECTORY` reads JSON from stdin with `username` (existing admin, optional only for a single administrator), `newUsername` (optional) and `password` (required). It never creates a database or user, preserves the user ID and revokes sessions and API tokens. The fnOS configuration wizard instead invokes `reset-fnos-admin DATA_DIRECTORY`, targeting only the existing administrator with ID 1 and retaining its username. Its fixed recovery password is time-limited and requires a direct local IPv4 login with immediate password replacement. Disable public forwarding during recovery. No public HTTP reset endpoint exists.
