<p align="center">
  <img src="app/assets/image/logo-light.png" alt="PicHost" width="96" />
</p>

<h1 align="center">PicHost</h1>

<p align="center"><strong>个人轻量图床</strong> · 图片放好，管理也要顺手</p>

<p align="center">Go + SQLite · 自托管 / 多用户 / Docker / 飞牛 fnOS / API · 本地磁盘或对象存储</p>

<p align="center">
  <a href="https://github.com/O96u/PicHost/releases/latest"><img src="https://img.shields.io/github/v/release/O96u/PicHost?style=flat-square&color=22c55e&label=version" alt="version" /></a>
  <a href="https://github.com/O96u/PicHost/releases/tag/v2.0.8"><img src="https://img.shields.io/badge/FPK-9.0--9.9%20MiB-64748b?style=flat-square&logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0ibm9uZSIgc3Ryb2tlPSJ3aGl0ZSIgc3Ryb2tlLXdpZHRoPSIyIiBzdHJva2UtbGluZWNhcD0icm91bmQiIHN0cm9rZS1saW5lam9pbj0icm91bmQiPjxwYXRoIGQ9Ik0xMiAyIDMgN3YxMGw5IDUgOS01VjdsLTktNVogTTMgN2w5IDUgOS01IE0xMiAxMnYxMCBNNy41IDQuNWw5IDUiLz48L3N2Zz4%3D" alt="FPK size (2.0.8)" /></a>
  <a href="https://github.com/O96u/PicHost/actions/workflows/release.yml"><img src="https://github.com/O96u/PicHost/actions/workflows/release.yml/badge.svg?branch=v2" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Nuxt-4-00DC82?style=flat-square&logo=nuxt.js&logoColor=white" alt="Nuxt 4" />
  <a href="https://hub.docker.com/r/muxui/pichost"><img src="https://img.shields.io/badge/Docker-muxui%2Fpichost-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker" /></a>
  <img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" />
</p>

<p align="center">
  <a href="#界面预览">预览</a> ·
  <a href="#特性">特性</a> ·
  <a href="#技术栈">技术栈</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="https://github.com/O96u/PicHost/releases">下载</a> ·
  <a href="README.en.md">English</a>
</p>

---

## 界面预览

沿用旧版界面截图供参考，实际界面以当前版本为准。

| 上传 | 图库 |
| :--: | :--: |
| ![上传](docs/screenshots/upload.png) | ![图库](docs/screenshots/gallery.png) |

| API | 标签管理 |
| :--: | :------: |
| ![API](docs/screenshots/api.png) | ![标签管理](docs/screenshots/tags.png) |

| 存储 | 设置 |
| :--: | :--: |
| ![存储](docs/screenshots/storage.png) | ![设置](docs/screenshots/settings.png) |

| 首次设置 | 从备份恢复 |
| :--: | :--: |
| ![首次设置](docs/screenshots/setup.png) | ![从备份恢复](docs/screenshots/setup-restore.png) |

| 操作日志 |
| :------: |
| ![操作日志](docs/screenshots/logs.png) |

## 特性

- **轻量原生运行**：Go + SQLite，前端静态资源嵌入单个可执行文件，运行时无需 Node.js；支持 Docker、Linux AMD64 / ARM64、飞牛 fnOS。
- **图片上传**：拖拽、点击、Ctrl+V 粘贴、批量上传；服务端原图 / WebP / 智能压缩，网页端可选预压缩；支持直链、Markdown、HTML、BBCode 等链接格式。
- **多用户与权限**：管理员与普通用户隔离，可选开放注册、用户配额和上传存储绑定；滑块、Turnstile、Cap 或无验证码登录。
- **多后端存储**：本地磁盘、Cloudflare R2、阿里云 OSS、腾讯云 COS、Amazon S3、MinIO、自定义 S3 兼容服务及 Telegram；代理访问或公开直跳、健康检测、跨存储迁移。
- **图库与标签**：搜索、筛选、网格/列表、批量操作、独立标签、缩略图、图片详情与有效期、回收站恢复及彻底删除。
- **随机图片**：默认关闭；管理员可创建自定义随机图片路径、允许和排除标签、用户范围。URL 参数不会影响筛选；旧 `/random` 不再内置，须手动创建规则。
- **域名与 CDN**：后台和图片域名分离、Referer 防盗链、多 HTTPS CDN 线路、浏览器延迟测速及回源检测；Cloudflare、EdgeOne、腾讯云 CDN 原生缓存刷新，其他厂商通过自建 Webhook。[配置说明](docs/cdn-routes.md)。
- **备份与恢复**：图片及索引归档、加密整站备份、离线恢复、存储迁移；支持已知布局的旧版数据迁移。
- **API 与 Twikoo**：每用户一个可撤销 Token，支持上传或管理自己的图片权限；兼容 PicGo、PicList、自定义 HTTP 上传及 Twikoo EasyImage `POST /api/index.php`。新生成 Token 加密保存，验证密码后可再次查看。
- **安装引导**：首次访问 Web 创建管理员；飞牛签名 FPK 支持安装向导、端口设置、注册选项、保留数据重装及账号与访问恢复。

## 技术栈

| 层级 | 技术 |
| ---- | ---- |
| 前端 | [Nuxt 4](https://nuxt.com) · [Nuxt UI 4](https://ui.nuxt.com) · [Vue 3](https://vuejs.org) · [Tailwind CSS 4](https://tailwindcss.com) · TypeScript |
| 后端 | [Go](https://go.dev) · net/http · REST API |
| 数据 | SQLite（modernc.org/sqlite）· `pichost-v2.db` |
| 图片处理 | [gen2brain/webp](https://github.com/gen2brain/webp) · Go image |
| 存储 | 本地磁盘 · [AWS SDK for Go v2](https://aws.amazon.com/sdk-for-go/) · S3 兼容服务 · Telegram |
| 国际化 | [@nuxtjs/i18n](https://i18n.nuxtjs.org)（简体中文 / English） |
| 质量与文档 | Go tests / race · Node.js tests · Playwright |
| 部署 | Docker · Linux AMD64 / ARM64 · 飞牛 fnOS FPK |

## 快速开始

### 1. Docker 部署

```bash
mkdir -p data
docker run -d \
  --name pichost \
  -p 6892:6892 \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  --security-opt no-new-privileges:true \
  --cap-drop ALL --cap-add DAC_OVERRIDE --cap-add FOWNER \
  muxui/pichost:latest
```

访问 `http://<主机IP>:6892`，按引导创建管理员。初始化前不要暴露公网；仅本机访问时可将端口绑定改为 `127.0.0.1:6892:6892`。

### 2. Docker Compose 部署

新建 `docker-compose.yml`：

```yaml
services:
  pichost:
    image: muxui/pichost:latest
    container_name: pichost
    ports:
      - "6892:6892"
    volumes:
      - ./data:/data
    restart: unless-stopped
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    cap_add:
      - DAC_OVERRIDE
      - FOWNER
```

```bash
mkdir -p data
docker compose up -d
```

访问 `http://<主机IP>:6892`。升级时使用 `docker compose pull && docker compose up -d`，保留原有 `/data` 挂载。Docker 镜像及标签见 [Docker Hub](https://hub.docker.com/r/muxui/pichost/tags)。

### 3. 飞牛 fnOS · 手动下载

以下为 2.0.8 正式版开发者签名安装包，更新版本见 [Releases](https://github.com/O96u/PicHost/releases/latest)。

| 架构 | 包大小 | 下载 |
| --- | ---: | --- |
| x86_64 | 9.9 MiB | [下载](https://github.com/O96u/PicHost/releases/download/v2.0.8/pichost_2.0.8_x86_64.fpk) |
| ARM64 | 9.0 MiB | [下载](https://github.com/O96u/PicHost/releases/download/v2.0.8/pichost_2.0.8_arm64.fpk) |

[SHA256 校验](https://github.com/O96u/PicHost/releases/download/v2.0.8/FPK-SHA256SUMS)

下载对应架构的 FPK，打开飞牛「应用中心 → 手动安装」，选择安装包和可用存储空间，按向导设置管理员、端口（默认 6892）及注册选项。

### 4. 飞牛 fnOS · 应用商店

打开飞牛「应用中心」，搜索 **PicHost图床**，如已上架且适配当前设备，直接点击安装；若暂未显示，请使用上面的 FPK 手动安装。商店上架及版本以应用中心实际展示为准。

### 飞牛运行设置与访问恢复

安装 2.0.6 或更高版本后，在飞牛应用中心打开 PicHost 的「运行设置」（配置），可修改管理后台端口，或选择以下一项恢复操作并点击「保存并重启」。恢复操作保留原端口，不删除图片或其他用户。

| 恢复操作 | 作用 |
| --- | --- |
| 不执行（默认） | 正常保存端口，不执行恢复 |
| 重置初始管理员密码 | 仅恢复 ID 为 1 且仍为管理员的账号，保留用户名 |
| 恢复滑块登录验证 | 恢复默认滑块，保留第三方验证服务密钥 |
| 清除域名及 CDN 配置 | 清除站点及图片域名、域名分离、CDN 路由、刷新配置与待处理刷新任务 |

忘记管理员密码时，先备份数据并关闭公网转发及反向代理。选择「重置初始管理员密码」并保存，临时恢复密码为 `123456`（15 分钟内有效）。通过局域网 IPv4 直连 NAS IP 和服务端口，使用原用户名、临时密码完成登录验证，并立即设置至少 8 位的新密码；设置成功后才会签发正常登录会话。旧会话和 API Token 会失效，请重新生成 Token 并更新客户端。若域名分离或登录验证阻止直连，先分别执行对应恢复操作。若 ID 1 不存在或不是管理员，拒绝恢复，不会创建新用户。正常安装仍需设置自己的密码，不存在通用默认登录密码。

相同恢复操作不会重复执行；需重试时先保存「不执行」，再重新选择。网页端「账号设置」仍支持验证当前密码后修改用户名及密码。FPK 仅监听 IPv4（TCP4），IPv6 用户可使用 IPv4 回源反代；此限制不改变 Docker 和 Linux 原生部署。详细故障排查参见 [部署与备份](packaging/README.md)。

### Linux 原生（可选）

| 架构 | 下载 |
| --- | --- |
| AMD64 | [下载](https://github.com/O96u/PicHost/releases/download/v2.0.8/pichost-2.0.8-linux-amd64.tar.gz) |
| ARM64 | [下载](https://github.com/O96u/PicHost/releases/download/v2.0.8/pichost-2.0.8-linux-arm64.tar.gz) |

[SHA256 校验](https://github.com/O96u/PicHost/releases/download/v2.0.8/SHA256SUMS)。解压后运行：

```bash
DATA_DIR=./data PORT=6892 ./pichost
```

### 发布渠道

正式版提供 Docker、双架构签名 FPK 与 Linux 原生包；Beta / RC 仅发布签名 FPK 及校验文件，不更新 Docker。包大小以 2.0.8 实际发布资产为例，后续版本可能变化。

## 升级与数据安全

- **Docker / 原生 v1 升级**：先停旧服务并完整备份原数据目录；已知 v1 数据布局可由启动程序自动迁移至独立的 `current/` 目录，保留原始数据。迁移失败时检查日志，不要删除数据库或重新初始化。
- **飞牛 v1 升级**：不要直接覆盖旧 FPK；先完整备份并在测试环境验证迁移及重装。真实设备升级仍需验证。
- **备份**：图片归档不是整站备份；加密整站备份应离线恢复到不存在的新目录，图片恢复到本地，需重新绑定远程存储和生成 Token。完整目录备份时保留数据库及 `secret.key`。
- **API Token**：旧版仅保存哈希的 Token 仍有效，但不能恢复完整值；重新生成一次后支持密码验证查看，原 Token 随即失效。API 上传不需要人工确认。
- **预压缩**：默认关闭。开发主线已支持保留分辨率、可选最大宽度、体积未减少则保留原文件及无损优先验证；转换可能移除元数据。开启后网页上传按当前实现确认压缩结果，API 不受影响。

相关资料：[CDN 配置](docs/cdn-routes.md) · [部署与备份](packaging/README.md) · [验收记录](packaging/ACCEPTANCE.md)。

## 本地开发

Windows（PowerShell）：Node.js 22、pnpm 10.34.10、Go 1.27.5。

在项目根目录安装依赖：

```powershell
npm.cmd install -g pnpm@10.34.10
pnpm.cmd install --frozen-lockfile
```

终端 1：启动 Go 后端（6892）。

```powershell
cd server
go run -mod=readonly -tags nodynamic .
```

终端 2：在项目根目录启动前端。

```powershell
pnpm.cmd dev
```

打开 `http://127.0.0.1:3000` 即可开发调试。

提交前可运行 `pnpm.cmd lint`、`pnpm.cmd typecheck`、`pnpm.cmd test`，以及在 `server` 目录执行 `go test -mod=readonly -tags nodynamic ./...`。

## 分支

| 分支 | 说明 |
| ---- | ---- |
| [**v2**](https://github.com/O96u/PicHost/tree/v2) | 默认主线：Go + SQLite，Docker / Linux / 飞牛 fnOS |
| [**v1**](https://github.com/O96u/PicHost/tree/v1) | 历史 Node.js 版本及文档 |
| [**cloudflare**](https://github.com/O96u/PicHost/tree/cloudflare) | 独立 Cloudflare Workers / R2 版本 |

## License

[GPL-3.0-only](LICENSE)

