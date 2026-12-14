# Docker 部署

适用于 NAS、Linux 和支持 Docker Compose 的环境。旧版升级请先备份并参阅 [旧版升级指南](./legacy-upgrade.md)，保留原有挂载。

## 1. 获取源码

```sh
git clone https://github.com/O96u/PicHost.git
cd PicHost
test -d data || sudo install -d -m 0750 -o 10001 -g 10001 data
docker compose up -d --build
```

当前仓库 Compose 默认映射本机 6893 到容器 6892。默认 `./data:/data` 持久化，旧版继续使用原挂载，容器以 UID/GID 10001 运行；如果使用绑定目录，请先授予相应权限。

## 2. 初始化

访问 http://127.0.0.1:6893。全新安装才需要创建管理员；升级时自动识别旧数据库、展示迁移阶段，完成后使用原账号登录。无需手动设置 DATA_DIR。局域网访问需要调整宿主机端口绑定；初始化完成前不要暴露公网。

## 3. 配置及维护

参见 [环境变量](./configuration.md)、[反向代理](./reverse-proxy.md) 和 [存储](./storage.md)。升级前备份，停止容器并重建；不要删除数据卷。查看日志：

```sh
docker compose logs -f pichost
```
