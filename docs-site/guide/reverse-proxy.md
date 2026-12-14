# 反向代理

建议由 Caddy/Nginx 负责 HTTPS，Go 服务使用独立数据目录。以下示例假设代理与 Docker 映射端口在同一主机；若代理运行在容器内，改为其可达的服务地址。

```caddy
pic.example.com {
    reverse_proxy 127.0.0.1:6893
}
```

配置 TRUSTED_PROXY_CIDRS 为 Go 实际看到的代理地址，不要信任所有网段。代理应覆盖 X-Forwarded-Host、X-Forwarded-Proto，正确处理 X-Forwarded-For。上传代理体积限制至少覆盖正常批量上传；备份恢复需要按实际归档大小单独评估。不要在管理/API 响应上启用公共缓存。

双域名见 [双域名分离](./domain-separation.md)。
