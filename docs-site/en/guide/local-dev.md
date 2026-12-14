# Local development and builds

Node 22, pnpm 10.34.10, Go 1.27.5. Go dependencies are locked in server/go.mod and go.sum. No system SQLite/libwebp development libraries required.

```sh
npm install -g pnpm@10.34.10
pnpm install --frozen-lockfile
cd server
go mod download
go run -mod=readonly -tags nodynamic .
```

In another terminal at repository root run pnpm dev; visit http://127.0.0.1:3000. The development proxy forwards /api, /images and /thumb to 6892. server/web/index.html is an API-only placeholder, not the production SPA.

```sh
pnpm lint && pnpm typecheck && pnpm test
(cd server && go test -mod=readonly -race -tags nodynamic ./...)
pnpm build
bash packaging/build-linux.sh
pnpm docs:build
```

Outputs in dist-v2/ include both Linux architectures and checksums. The build embeds .output/public. Docs development: pnpm docs:dev. Source layout: app/ (Nuxt), server/ (Go), i18n/ (translations), docs-site/ (docs), packaging/ (build/verification), tests/ (frontend/browser).
