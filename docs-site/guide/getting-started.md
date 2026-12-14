# 快速开始

选择适合自己的部署方式。应用运行不需要 Node.js。旧版升级请先备份并参照 [旧版升级指南](./legacy-upgrade.md)。

| 部署方式 | 适用环境 | 安装方式 |
| --- | --- | --- |
| [Docker](./docker-deployment.md) | NAS、Linux、容器环境 | Compose 启动，网页初始化 |
| [飞牛 fnOS](./fnos-deployment.md) | 飞牛 NAS | 下载签名 FPK，安装向导配置账号与端口 |
| [原生 Linux](./local-dev.md) | x86_64 / ARM64 Linux | 下载或构建 Go 二进制 |

安装后可上传图片、管理图库和存储；API 页面生成个人 Token。管理员可配置用户、站点、权限和备份。完整恢复须停止目标实例，参见 [存储与备份](./storage.md)。
