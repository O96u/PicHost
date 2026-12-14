# 环境变量与配置

原生程序从进程环境读取变量，不会自动加载 .env。Docker Compose 可显式传入变量。

| 变量 | 用途 |
| --- | --- |
| DATA_DIR | 可选覆盖项；默认 ./data，容器 /data，无需设置 |
| PORT | 默认 6892 |
| TRUSTED_PROXY_CIDRS | 可信代理 IP/CIDR，逗号分隔；默认不信任转发头 |
| SITE_BASE_URL | 可选站点 origin，作为未配置站点地址时的回退 |
| SETUP_TOKEN | 可选初始化保护；设置后 POST /api/setup 必须携带 X-Setup-Token，普通 Web 初始化不适用 |

不再支持全局 API_UPLOAD_TOKEN、ADMIN_SECRET、NUXT_*、旧图片路径开关、DEV_BYPASS_ACCESS。TRUST_PROXY=true 不再授予信任。

## 后台设置

上传大小上限 10 MiB/张、最多 10 张/次；可调整允许格式、限流、压缩模式、WebP 质量、去重、EXIF 清理、回收站及保留策略。新路径固定为 images/年/月/随机ID.扩展名。登录验证支持滑块、Turnstile、Cap；滑块并非强机器人防御。其他配置经管理员页面保存至 SQLite，密钥加密保存。
