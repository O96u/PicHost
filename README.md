# PicHost

轻量、自托管图床。Go + SQLite 后端、Nuxt UI 前端，编译为一个独立二进制。支持本地磁盘、S3 兼容存储和 Telegram。

> 当前版本为测试版 `v2.0.0-beta.7`，接入旧版数据迁移。请先备份并在测试副本验证，飞牛实机升级仍待验证。详见 [旧版升级指南](docs-site/guide/legacy-upgrade.md)。旧版本见 [v1 分支](https://github.com/O96u/PicHost/tree/v1)，独立 Workers 版本见 [cloudflare 分支](https://github.com/O96u/PicHost/tree/cloudflare)。

## 功能

- 拖拽、粘贴、批量上传，原图/WebP/智能压缩，标签、图库、回收站、缩略图。
- 管理员与普通用户、配额、存储绑定，每用户一个可撤销的 API Token。
- 多存储、健康检测、数据迁移、图片备份、加密整站备份及离线恢复。
- 双域名分离、Referer 防盗链、滑块 / Turnstile / Cap 登录验证。

## Docker 部署

```sh
test -d data || sudo install -d -m 0750 -o 10001 -g 10001 data
docker compose up -d --build
```

打开 http://127.0.0.1:6893；全新安装创建管理员，旧版迁移后使用原账号登录。默认挂载 `./data:/data`，升级继续沿用原映射，无需设置 DATA_DIR；Web 显示启动及迁移阶段。容器用户 UID/GID 10001，端口仅绑定回环地址。局域网访问需主动调整端口映射。初始化前勿暴露公网。

## 开发与打包

Node.js 22、pnpm 10.34.10、Go 1.27.5（构建基线）。

```sh
npm install -g pnpm@10.34.10
pnpm install --frozen-lockfile
pnpm build
bash packaging/build-linux.sh
```

输出 Linux AMD64 / ARM64 压缩包及 SHA256SUMS。开发时先在 server/ 运行 go run -mod=readonly -tags nodynamic .，根目录再运行 pnpm dev。原生运行不需要 Node.js。

## 飞牛 fnOS 安装

从 [Releases](https://github.com/O96u/PicHost/releases) 下载适合设备架构的开发者签名 FPK（x86_64 或 ARM64）。进入应用中心 → 手动安装，选择 FPK 和安装存储空间，填写管理员账号、密码、确认密码及后台端口（默认 6892），安装完成后从桌面打开 PicHost图床并登录。原生运行无需 Docker 或 Node.js。

旧版升级请先备份并参照 [迁移指南](docs-site/guide/legacy-upgrade.md)；兼容版本升级会保留数据、账号和端口。详见 [飞牛安装指南](docs-site/guide/fnos-deployment.md)。

## 文档

[快速开始](docs-site/guide/getting-started.md) · [环境变量](docs-site/guide/configuration.md) · [API](docs-site/guide/api.md) · [存储与备份](docs-site/guide/storage.md) · [开发](docs-site/guide/local-dev.md) · [验收记录](packaging/ACCEPTANCE.md) · [English](README.en.md)

GPL-3.0-only
