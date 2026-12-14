# Cloudflare / CF 优选部署

## 一、推荐方式

PicHost Go 服务运行在 NAS、Docker 或 VPS 上。Cloudflare 橙云、优选线路、反向代理与 R2 存储是不同功能，不需要将本体部署成 Worker。

**网络线路可以改变，域名身份不能改变：管理域 → 管理域，图片域 → 图片域。**

```text
admin.example.com → Cloudflare 边缘 / 优选线路 → admin Host → 反代 → PicHost
img.example.com   → Cloudflare 边缘 / 优选线路 → img Host   → 反代 → PicHost
```

- 配置两个实际域名的 DNS 和证书；普通橙云使用 Proxied，SSL/TLS 建议 Full (strict)，源站证书需有效。
- CF 优选 IP 或优选 CNAME 只能改变连接线路；浏览器使用的域名必须仍有有效证书、正确的 Cloudflare 路由和相应源站配置。并非任意 CF IP/CNAME 都能使用。
- 两条反代指向同一服务地址，保留原 Host。后台设置中填真实 HTTPS 管理域与图片域，按 [双域名分离](./domain-separation.md) 配置。
- 不要暴露 PicHost 内部端口。仅使用橙云直连源站时，可在源站防火墙限制 [Cloudflare 回源网段](https://www.cloudflare.com/ips/)；Tunnel、其他代理或内网入口应按实际拓扑单独限制。

## 二、可信代理与真实 IP

反代必须覆盖 X-Forwarded-Host / X-Forwarded-Proto，保留对应公开域名和 HTTPS 协议。TRUSTED_PROXY_CIDRS 只填写 Go 实际看到的可信反代 IP/CIDR；若需从 X-Forwarded-For 链提取客户端 IP，应按实际链路配置所有可信跳点。不要信任全网，也不要直接信任来自公网客户端的 CF-Connecting-IP。使用 Cloudflare 时，应在确认请求来自 Cloudflare 后，由源站反代清洗客户端 IP 转发链。未配置可信代理时应用不会信任任意转发头，IP 限流可能集中在代理 IP。

## 三、缓存与防盗链

| 路径或域名 | CF 缓存策略 |
| --- | --- |
| 管理域全部请求 | Bypass cache |
| 图片域原图、缩略图 | 默认尊重源站 Cache-Control |
| 图片域启用 Referer 防盗链 | Bypass cache（不要依赖 Vary: Referer） |
| 403 / 404 / 503 | 不设置强制 Edge TTL，不缓存错误 |

应用对非图片及错误响应发送 no-store；受防盗链保护的图片响应另有 Cloudflare-CDN-Cache-Control: no-store。不要设置 Cache Everything 或忽略源站 Cache-Control 的 Edge TTL。旧缓存可能绕开新的策略，修改防盗链、域名或删除策略后应清除相关缓存并验证；不保证已被客户端缓存的内容立即失效。图片删除/回收站需要及时失效时，选择图片域 Bypass cache。

参见 Cloudflare 官方 [Cache Rules](https://developers.cloudflare.com/cache/how-to/cache-rules/settings/) 和 [Origin Cache Control](https://developers.cloudflare.com/cache/concepts/cache-control/)。

## 四、Workers / Pages

不建议整站通过 pages.dev / workers.dev 或跨域 fetch 代理。本项目应用本体不能直接作为 Cloudflare Worker 部署。已有橙云源站需要边缘处理时，优先考虑 [Worker Routes](https://developers.cloudflare.com/workers/configuration/routing/routes/)，分别针对两个域名，保持原请求 Host，并明确限制允许的路径。不要让图片域请求 fetch 到管理域；源站无法知道已被代理改写的原始域名身份，不能仅依赖应用侧 Host 检查弥补这一错误。

## 五、验证

使用替换后的真实域名和一张已有图片 URL（不要用测试占位路径当作成功检查）：

```sh
curl -I https://admin.example.com/
curl -I https://img.example.com/
curl -I https://img.example.com/api/health
curl -I https://img.example.com/images/2026/12/EXISTING.png
curl -I https://admin.example.com/images/2026/12/EXISTING.png
curl -I -e https://blocked.example/ https://img.example.com/images/2026/12/EXISTING.png
```

依次应为正常后台、404、404、已有图片正常、404、启用防盗链且未列入白名单时 403。检查 Cache-Control、CF-Cache-Status 与代理最终收到的 Host；启用防盗链时，不应有共享缓存 HIT。检查管理域登录、上传、图库缩略图及 PicGo/Twikoo 返回的图片域 URL。实际 CF 账号、优选服务、线路、证书和回源配置仍需按部署环境验证。

## 六、R2 与 Workers 分支

R2 通过存储页 S3 兼容后端接入：Endpoint 为 https://ACCOUNT_ID.r2.cloudflarestorage.com、Region 为 auto，配置桶及受限 Access Key / Secret。使用公开桶地址可绕过应用防盗链；需要应用访问控制时选择代理出图。真实 R2 账号验收仍待完成。

独立 Workers 实现见 [cloudflare 分支](https://github.com/O96u/PicHost/tree/cloudflare)，其数据格式与 Go 服务不互通。
