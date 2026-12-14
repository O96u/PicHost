# PicHost v2

Go 单二进制图床，嵌入 Nuxt UI，支持本地、S3 兼容存储及 Telegram。当前 main 为 v2.0.0-beta.2 开发分支，尚未正式发布。

**v2 必须全新安装，不支持直接升级 v1 数据库或恢复 v1 备份。** v1 源码与原版文档保留在 [v1 分支](https://github.com/O96u/PicHost/tree/v1)，Cloudflare 版本独立维护。原有 v1 Docker latest 不会被测试版覆盖。

## Docker 本地测试

```sh
docker compose up -d --build
```

访问 http://127.0.0.1:6893 。默认仅绑定回环地址；需要局域网访问时显式修改端口映射。首次设置完成前不要暴露到公网。独立数据卷 pichost-v2，容器 UID/GID 10001；绑定目录需提前授权。

## 开发与构建

Node.js 22 / npm 11，Go 1.27.5（当前构建基线）。

```sh
npm ci
npm run build
bash packaging/build-linux.sh
```

产物在 dist-v2/，包含 Linux AMD64、ARM64 和 SHA256SUMS。开发模式先在 backend 执行 go run -tags nodynamic .，然后在根目录 npm run dev。

## 飞牛 fnOS

安装官方 fnpack 后，使用 bash packaging/build-fpk.sh amd64（或 arm64）构建原生包。仅本地调试可加 --nosign。采用独立应用标识 pichost-v2 和端口 6893，不覆盖 v1。尚需真实 fnOS 安装、启停、卸载及签名验证。

## API 与数据

- 上传 POST /api/images/upload，Auth-Token 请求头，multipart image/file/files；响应 items[0].url。
- Twikoo EasyImage：POST /api/index.php，multipart image 和 token。
- 单用户单 Token；上传/管理权限可切换。整站加密备份使用 restore-site 离线恢复到新目录。
- [后端说明](backend/README.md) · [API 与部署说明](packaging/README.md) · [English](README.en.md)

GPL-3.0-only
