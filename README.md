# PicHost

轻量、自托管图床。Go + SQLite 后端、Nuxt UI 前端，编译为一个独立二进制。支持本地磁盘、S3 兼容存储和 Telegram。

> 当前版本为测试版 `v2.0.0-beta.10`，接入旧版数据迁移。请先备份并在测试副本验证，飞牛实机升级仍待验证。项目文档统一在 [MuxUI · PicHost](https://muxui.com/projects/pichost) 更新。旧版本见 [v1 分支](https://github.com/O96u/PicHost/tree/v1)，独立 Workers 版本见 [cloudflare 分支](https://github.com/O96u/PicHost/tree/cloudflare)。

## 功能

- 拖拽、粘贴、批量上传，原图/WebP/智能压缩，标签、图库、回收站、缩略图。客户端预压缩默认关闭，开启后默认保留分辨率，可选最大宽度、有损质量或无损优先；仅在体积变小后转换，上传前可确认体积和尺寸变化。无损优先仅在浏览器生成真实无损 WebP 且解码像素验证通过时转换，否则保留原文件；元数据不保证保留。服务端压缩策略优先。
- 管理员与普通用户、配额、存储绑定，每用户一个可撤销的 API Token。
- 多存储、健康检测、数据迁移、图片备份、加密整站备份及离线恢复。
- 双域名分离、Referer 防盗链、滑块 / Turnstile / Cap 登录验证。
- 多 CDN 访问线路、浏览器延迟测速、回源检测及自动缓存刷新（Cloudflare、EdgeOne、腾讯云 CDN 原生接口，其他厂商通过 Webhook）；[配置说明](docs/cdn-routes.md)。

## 下载与版本渠道

| 渠道 | GitHub Releases | Docker Hub |
| --- | --- | --- |
| 正式版 | x86_64 / ARM64 签名 FPK、Linux AMD64 / ARM64、SHA256 校验文件 | 发布正式版本镜像 |
| Beta / RC | 仅 x86_64 / ARM64 签名 FPK、FPK-SHA256SUMS | 不发布预览镜像 |

从 [Releases](https://github.com/O96u/PicHost/releases) 正文的快捷下载入口选择设备架构。测试版仅供飞牛测试，请先备份数据；Docker 用户使用正式版。历史已发布镜像不删除。内部 Docker 构建、Linux 和安全验收继续执行。

问题反馈请使用 [Issue 提交模板](https://github.com/O96u/PicHost/issues/new/choose)，先阅读官网文档、搜索已有问题，Bug 反馈只需填写版本、部署方式和问题描述，环境、复现细节及脱敏日志按需补充；不要公开 Token、密码或私有访问链接。

## Docker 部署

```sh
mkdir -p data
docker compose up -d --build
```

打开 http://127.0.0.1:6893；全新安装创建管理员，旧版迁移后使用原账号登录。默认挂载 `./data:/data`，升级继续沿用原映射，无需设置 DATA_DIR；Web 显示启动及迁移阶段。Docker 默认恢复旧版 UID/GID 0:0，沿用旧目录权限，不递归修改所有权。Compose 保留 no-new-privileges，移除其他 Linux capabilities，仅保留 DAC_OVERRIDE、FOWNER 兼容旧目录及历史测试版文件权限。若采用 rootless Docker、用户命名空间或 NFS root-squash，仍需确保存储授权正确。不要启用特权模式或挂载 Docker socket。端口仅绑定回环地址。局域网访问需主动调整端口映射。初始化前勿暴露公网。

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

从 [Releases](https://github.com/O96u/PicHost/releases) 下载适合设备架构的开发者签名 FPK（x86_64 或 ARM64）。进入应用中心 → 手动安装，选择 FPK 和安装存储空间，填写管理员账号、密码、确认密码、后台端口（默认 6892）及开放用户注册选项（默认关闭），安装完成后从桌面打开 PicHost图床并登录。域名分离和 CDN 线路均在后台配置，使用 IP 与端口即可完成初始安装。原生运行无需 Docker 或 Node.js。

旧版升级请先备份原数据目录；兼容版本升级会保留数据、账号和端口。升级前确认两条反代及 HTTPS 可用，旧版数据由启动程序自动识别。误配置域名导致后台不可访问时，可在受信网络内备份数据后执行 `docker exec pichost pichost clear-domains`（第一个 pichost 为容器名）。

## 文档

[项目官网与使用文档](https://muxui.com/projects/pichost) · [验收记录](packaging/ACCEPTANCE.md) · [English](README.en.md)

GPL-3.0-only

### 设置与备份安全说明

误配置人机验证无法登录时，请先备份数据、限制公网访问，再使用本地命令 `docker exec pichost pichost reset-login-verification` 恢复滑块验证（保留第三方密钥）。双域名恢复仍使用 `clear-domains`。普通图片备份仅含图片与基础索引；加密整站备份恢复到不存在的新目录，图片统一落本地，需重新绑定存储和生成 Token。单次上限 10 万张 / 20 GiB，整站元数据上限 64 MiB。任务期间存储写入可能暂停。远程复制使用分片上传及读取校验；请在 S3 配置未完成分片生命周期清理以处理进程异常退出。备份文件删除不可撤销，任务记录仍保留。

### API Token 查看

每个账号仍只保留一个 Token。新生成的 Token 使用哈希鉴权及 AES-GCM 加密保存，默认仅显示前缀；通过当前账号密码验证后可查看、复制完整值，60 秒后自动隐藏。旧版本仅保存哈希的 Token 继续有效，但不能找回；如需重复查看，重新生成一次并更新已有客户端。撤销、密码变更、账号禁用或角色变更仍使旧 Token 失效。加密整站备份恢复不恢复会话或 Token；请保管数据目录及 secret.key，避免丢失加密密钥。
