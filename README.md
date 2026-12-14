<p align="center">
  <img src="app/assets/image/logo-light.png" alt="PicHost" width="96" />
</p>

<h1 align="center">PicHost</h1>

<p align="center"><strong>个人轻量图床</strong> · 图片放好，管理也要顺手</p>

<p align="center">Go + SQLite · 自托管 / 多用户 / Docker / 飞牛 fnOS / API · 本地磁盘或对象存储</p>

<p align="center">
  <a href="https://github.com/O96u/PicHost/blob/v2/package.json"><img src="https://img.shields.io/github/package-json/v/O96u/PicHost/v2?style=flat-square&color=22c55e" alt="version" /></a>
  <a href="https://github.com/O96u/PicHost/actions/workflows/ci.yml"><img src="https://github.com/O96u/PicHost/actions/workflows/ci.yml/badge.svg?branch=v2" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Nuxt-4-00DC82?style=flat-square&logo=nuxt.js&logoColor=white" alt="Nuxt 4" />
  <a href="https://hub.docker.com/r/muxui/pichost"><img src="https://img.shields.io/badge/Docker-muxui%2Fpichost-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" /></a>
  <img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" />
</p>

<p align="center">
  <a href="https://muxui.com/projects/pichost">文档</a> ·
  <a href="#界面预览">预览</a> ·
  <a href="#特性">特性</a> ·
  <a href="#技术栈">技术栈</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="https://github.com/O96u/PicHost/releases">下载</a> ·
  <a href="README.en.md">English</a>
</p>

---

> 当前 `v2` 为 Go 重构主线，版本 `v2.0.0`。实际发布状态见 [Releases](https://github.com/O96u/PicHost/releases)。旧版用户升级前请完整备份并在独立环境验证。

## 界面预览

PicHost 提供响应式上传页、网格/列表图库、图片详情、API 文档及管理后台，支持简体中文、English 和明暗主题。

- [项目官网与界面介绍](https://muxui.com/projects/pichost)
- [使用教程](https://muxui.com/projects/pichost#product-setup)

新版界面截图待正式版验收后更新；[v1 历史界面](https://github.com/O96u/PicHost/tree/v1#界面预览) 仅供旧版参考。

## 特性

- **轻量原生运行**：Go + SQLite，前端静态资源嵌入单个可执行文件，运行时无需 Node.js；支持 Docker、Linux AMD64 / ARM64、飞牛 fnOS。
- **图片上传**：拖拽、点击、Ctrl+V 粘贴、批量上传；服务端原图 / WebP / 智能压缩，网页端可选预压缩；支持直链、Markdown、HTML、BBCode 等链接格式。
- **多用户与权限**：管理员与普通用户隔离，可选开放注册、用户配额和上传存储绑定；滑块、Turnstile、Cap 登录验证。
- **多后端存储**：本地磁盘、Cloudflare R2、阿里云 OSS、腾讯云 COS、Amazon S3、MinIO、自定义 S3 兼容服务及 Telegram；代理访问或公开直跳、健康检测、跨存储迁移。
- **图库与标签**：搜索、筛选、网格/列表、批量操作、独立标签、缩略图、图片详情与有效期、回收站恢复及彻底删除。
- **域名与 CDN**：后台和图片域名分离、Referer 防盗链、多 HTTPS CDN 线路、浏览器延迟测速及回源检测；Cloudflare、EdgeOne、腾讯云 CDN 原生缓存刷新，其他厂商通过自建 Webhook。[配置说明](docs/cdn-routes.md)。
- **备份与恢复**：图片及索引归档、加密整站备份、离线恢复、存储迁移；支持已知布局的旧版数据迁移。
- **API 与 Twikoo**：每用户一个可撤销 Token，支持上传或管理自己的图片权限；兼容 PicGo、PicList、自定义 HTTP 上传及 Twikoo EasyImage `POST /api/index.php`。新生成 Token 加密保存，验证密码后可再次查看。
- **安装引导**：首次访问 Web 创建管理员；飞牛签名 FPK 支持安装向导、端口设置、注册选项及保留数据重装。

## 技术栈

| 层级 | 技术 |
| ---- | ---- |
| 前端 | [Nuxt 4](https://nuxt.com) · [Nuxt UI 4](https://ui.nuxt.com) · [Vue 3](https://vuejs.org) · [Tailwind CSS 4](https://tailwindcss.com) · TypeScript |
| 后端 | [Go](https://go.dev) · net/http · REST API |
| 数据 | SQLite（modernc.org/sqlite）· `pichost-v2.db` |
| 图片处理 | [gen2brain/webp](https://github.com/gen2brain/webp) · Go image |
| 存储 | 本地磁盘 · [AWS SDK for Go v2](https://aws.amazon.com/sdk-for-go/) · S3 兼容服务 · Telegram |
| 国际化 | [@nuxtjs/i18n](https://i18n.nuxtjs.org)（简体中文 / English） |
| 质量与文档 | Go tests / race · Node.js tests · Playwright · [项目官网](https://muxui.com/projects/pichost) |
| 部署 | Docker · Linux AMD64 / ARM64 · 飞牛 fnOS FPK |

## 快速开始

### Docker

从 [Docker Hub](https://hub.docker.com/r/muxui/pichost/tags) 确认正式镜像已发布后，可直接运行（示例为 `v2.0.0`，保留实际旧版挂载）：

```bash
mkdir -p data
docker run -d \
  --name pichost \
  -p 127.0.0.1:6892:6892 \
  -v ./data:/data \
  --restart unless-stopped \
  --security-opt no-new-privileges:true \
  --cap-drop ALL --cap-add DAC_OVERRIDE --cap-add FOWNER \
  muxui/pichost:2.0.0
```

也可从源码构建：

```bash
git clone -b v2 https://github.com/O96u/PicHost.git
cd PicHost
mkdir -p data
docker compose up -d --build
```

Docker CLI 示例打开 `http://127.0.0.1:6892`，仓库 Compose 示例打开 `http://127.0.0.1:6893`，按引导完成设置。容器内部端口为 6892，默认持久化目录为 `./data:/data`。如需局域网访问，请明确调整 Compose 的端口绑定；初始化前不要直接暴露公网。

已有 Docker 用户升级时继续使用原数据挂载和端口映射；不要新建空目录替代原数据。详细部署及升级说明见 [安装指南](https://muxui.com/projects/pichost#docker)。

### 飞牛 fnOS

1. 在 [Releases](https://github.com/O96u/PicHost/releases) 下载对应设备架构的开发者签名 FPK（x86_64 或 ARM64）。
2. 应用中心 → 手动安装，选择安装包及系统提供的存储空间。
3. 首次安装填写管理员账号、密码、确认密码、后台端口（默认 6892）及开放注册选项（默认关闭）。
4. 从飞牛桌面打开 PicHost图床。后台与图片域名分离、CDN 均在应用设置中配置。

详细说明：[飞牛安装](https://muxui.com/projects/pichost#fnos)。

### Linux 原生

从 [Releases](https://github.com/O96u/PicHost/releases) 下载已发布正式版对应架构的 Linux 压缩包并校验 SHA256。解压后在受信网络运行：

```bash
DATA_DIR=./data PORT=6892 ./pichost
```

默认无需安装 Node.js、数据库服务或 Docker。

### 下载与版本渠道

| 渠道 | GitHub Releases | Docker Hub |
| ---- | ---- | ---- |
| 正式版 | 双架构签名 FPK、Linux 原生压缩包及 SHA256 校验文件 | 正式版本镜像 |
| Beta / RC | 双架构签名 FPK、FPK-SHA256SUMS | 不再发布测试镜像 |

新版本 Release 正文提供对应架构的快捷下载。历史测试版产物不受新发布策略影响。Docker `latest` 仅在正式版验收后显式切换；建议按实际已发布版本选择镜像标签。

## 升级与数据安全

- **Docker / 原生 v1 升级**：先停旧服务并完整备份原数据目录；已知 v1 数据布局可由启动程序自动迁移至独立的 `current/` 目录，保留原始数据。迁移失败时检查日志，不要删除数据库或重新初始化。
- **飞牛 v1 升级**：不要直接覆盖旧 FPK；先完整备份并按 [升级教程](https://muxui.com/projects/pichost#upgrade) 在测试环境验证迁移及重装。真实设备升级仍需验证。
- **备份**：图片归档不是整站备份；加密整站备份应离线恢复到不存在的新目录，图片恢复到本地，需重新绑定远程存储和生成 Token。完整目录备份时保留数据库及 `secret.key`。
- **API Token**：旧版仅保存哈希的 Token 仍有效，但不能恢复完整值；重新生成一次后支持密码验证查看，原 Token 随即失效。API 上传不需要人工确认。
- **预压缩**：默认关闭。开发主线已支持保留分辨率、可选最大宽度、体积未减少则保留原文件及无损优先验证；转换可能移除元数据。开启后网页上传按当前实现确认压缩结果，API 不受影响。

更多说明：[旧版升级](https://muxui.com/projects/pichost#upgrade) · [备份与恢复](https://muxui.com/projects/pichost#backup) · [API](https://muxui.com/projects/pichost#api) · [验收记录](packaging/ACCEPTANCE.md)。

## 本地开发

构建基线：Node.js 22、pnpm 10.34.10、Go 1.27.5。

```bash
npm install -g pnpm@10.34.10
pnpm install --frozen-lockfile
pnpm build
bash packaging/build-linux.sh
```

原生构建产物位于 `dist-v2/`。开发时在 `server/` 运行 `go run -mod=readonly -tags nodynamic .`，根目录运行 `pnpm dev`。提交前运行 `pnpm lint`、`pnpm typecheck`、`pnpm test` 及 Go 测试。

## 文档与反馈

**详细使用文档**（安装、升级、存储、CDN、API、备份等）：[MuxUI · PicHost](https://muxui.com/projects/pichost)。

[提交 Issue](https://github.com/O96u/PicHost/issues/new/choose)：Bug 反馈只需版本、部署方式及问题描述；环境、复现细节、日志和截图按需提供。请先搜索已有问题，勿公开 Token、密码和存储密钥。

| 分支 | 说明 |
| ---- | ---- |
| [**v2**](https://github.com/O96u/PicHost/tree/v2) | 默认主线：Go + SQLite，Docker / Linux / 飞牛 fnOS |
| [**v1**](https://github.com/O96u/PicHost/tree/v1) | 历史 Node.js 版本及文档 |
| [**cloudflare**](https://github.com/O96u/PicHost/tree/cloudflare) | 独立 Cloudflare Workers / R2 版本 |

## License

[GPL-3.0-only](LICENSE)

## 友链

[LINUX DO](https://linux.do/)
