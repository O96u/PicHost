# 反向代理

建议由 Caddy/Nginx 负责 HTTPS，Go 服务使用独立数据目录。以下示例假设代理与 Docker 映射端口在同一主机；若代理运行在容器内，改为其可达的服务地址。

```caddy
pic.example.com {
    reverse_proxy 127.0.0.1:6893
}
```

配置 TRUSTED_PROXY_CIDRS 为 Go 实际看到的代理地址，不要信任所有网段。代理应覆盖 X-Forwarded-Host、X-Forwarded-Proto，正确处理 X-Forwarded-For。上传代理体积限制至少覆盖正常批量上传；备份恢复需要按实际归档大小单独评估。不要在管理/API 响应上启用公共缓存。

双域名见 [双域名分离](./domain-separation.md)。

## Cloudflare 与双域名

两个 HTTPS 站点保留原 Host，分别转发到同一个 PicHost 服务。具体部署、优选线路、缓存策略与排错见 [Cloudflare / CF 优选部署](./cloudflare-deployment.md)。源站不应直接对公网暴露应用端口。管理域必须绕过 CDN 公共缓存，反代不应强制改写图片域为管理域。
