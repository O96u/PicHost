# Local development and builds

Node 22, npm 11, Go 1.27.5. Go dependencies are locked in server/go.mod and go.sum. No system SQLite/libwebp development libraries required.

```sh
npm ci
cd server
go mod download
go run -mod=readonly -tags nodynamic .
```

In another terminal at repository root run npm run dev; visit http://127.0.0.1:3000. The development proxy forwards /api, /images and /thumb to 6892. server/web/index.html is an API-only placeholder, not the production SPA.

```sh
npm run lint && npm run typecheck && npm test
(cd server && go test -mod=readonly -race -tags nodynamic ./...)
npm run build
bash packaging/build-linux.sh
npm run docs:build
```

Outputs in dist-v2/ include both Linux architectures and checksums. The build embeds .output/public. Docs development: npm run docs:dev. Source layout: app/ (Nuxt), server/ (Go), i18n/ (translations), docs-site/ (docs), packaging/ (build/verification), tests/ (frontend/browser).
