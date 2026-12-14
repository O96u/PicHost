# 双域名分离

## 推荐架构

一个 PicHost 实例、一个内部端口（默认 6892），两个域名分别反代到同一实例。设置 → 域名与反代中填写完整的公网 origin（不要包含子路径），开启分离。

| 域名 | 用途 |
| --- | --- |
| https://admin.example.com | 后台、登录、API、PicGo、Twikoo/EasyImage 上传 |
| https://img.example.com | 图片原图、缩略图及迁移保留的旧图片直链 |

启用后管理域访问图片路径返回 404，图片域访问后台、API（包括启动状态接口）返回 404，第三 Host 同样返回 404。直接 loopback 健康检查有受限例外。服务启动和迁移期间只提供不含站点数据的临时状态页面，正常服务未开放；完成后执行上述 Host 隔离。

## 反向代理

以下为已配置 HTTPS 站点的 location 片段；两个站点分别使用相同的片段，必须保留各自原始 Host。端口以实际 Docker 映射为准。

```nginx
location / {
    proxy_pass http://127.0.0.1:6893;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    client_max_body_size 110m;
}
```

Caddy、NPM、Lucky 同理。不要把图片域的 Host 强制改成管理域。只信任应用实际看到的反代 IP/CIDR；不信任来自普通客户端的 X-Forwarded-*。详细见 [反向代理](./reverse-proxy.md)。

若经过 TLS 终止且没有信任代理，显式配置 HTTPS 管理域并保留同一 Host 可避免登录 Origin 与 Cookie 协议判断错误；真实客户端 IP 和转发头仍需正确配置可信代理。设置页区分当前检测地址和配置的公网地址。

## 保存与恢复

先检查两条 DNS、证书、代理以及管理域能正常打开，再启用分离。关闭分离只关闭隔离，保留已填域名；如需恢复默认自动检测，可清空管理域和图片域。

误配置导致后台 404 时，先在可信内网或控制台操作、备份数据，然后执行：

```sh
docker exec pichost pichost clear-domains
```

将第一个 pichost 替换为真实容器名。原生部署执行 `pichost clear-domains /实际数据目录`。命令仅清空当前数据库中的两个域名并关闭分离，不迁移、不初始化、不删除图片；如果有多个冲突数据目录会拒绝操作。若另有 SITE_BASE_URL 环境变量，仍需检查该值。恢复后从可信管理入口登录并重新配置；恢复期间源站不可对不可信网络开放。

旧版原地迁移根据原先两个不同域名恢复分离状态；已完成迁移的旧测试版本不会被强制改写隔离开关，请核对设置。历史备份导入不自动启用分离。新图片使用日期路径，旧外链别名继续兼容。

## 测试清单

| 请求 | 期望 |
| --- | --- |
| 管理域 / 与 /api/health | 正常 |
| 管理域 /images/… 与 /thumb/images/… | 404 |
| 图片域 /、/settings、/api/health | 404 |
| 图片域已有图片及旧版外链 | 正常 |
| 未配置的第三域名 | 404 |
| 从管理域上传后响应 URL | 图片域 |

启用 Referer 防盗链后，管理域与图片域自动允许，其他来源按精确域名白名单判断；无 Referer 允许直接访问，不等同于身份鉴权。被保护的响应禁止共享缓存。Cloudflare 配置见 [Cloudflare / CF 优选部署](./cloudflare-deployment.md)。
