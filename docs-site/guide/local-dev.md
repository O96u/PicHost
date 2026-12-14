# 本地开发与构建

工具链：Node.js 22、pnpm 10.34.10、Go 1.27.5。server/go.mod 和 go.sum 已锁定 Go 模块。无需安装系统 libwebp 或 SQLite 开发库。

```sh
npm install -g pnpm@10.34.10
pnpm install --frozen-lockfile
cd server
go mod download
go run -mod=readonly -tags nodynamic .
```

另一个终端在仓库根目录执行 pnpm dev，打开 http://127.0.0.1:3000。开发代理转发 /api、/images、/thumb 到 6892。Go API 独立运行；server/web/index.html 是 API-only 占位页面，不是正式前端。

## 测试与构建

```sh
pnpm lint && pnpm typecheck && pnpm test
(cd server && go test -mod=readonly -race -tags nodynamic ./...)
pnpm build
bash packaging/build-linux.sh
pnpm docs:build
```

打包脚本将 .output/public 嵌入 Go，输出 dist-v2/ 双架构压缩包及校验文件。Docker 使用同一源码。开发文档 pnpm docs:dev。

## 目录

| 目录 | 用途 |
| --- | --- |
| app/ | Nuxt UI |
| server/ | Go API、SQLite、存储、任务与测试 |
| server/web/ | 嵌入式前端占位资源 |
| i18n/ | 中英文 |
| docs-site/ | 文档 |
| packaging/ | Linux、飞牛、性能与验收工具 |
| tests/ | 前端契约与浏览器测试 |
