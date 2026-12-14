# Reverse proxy

Terminate HTTPS with Caddy or Nginx. Example assumes proxy and host port mapping are on the same host:

```caddy
pic.example.com {
    reverse_proxy 127.0.0.1:6893
}
```

For container proxies use the reachable service address instead. Set TRUSTED_PROXY_CIDRS to the actual proxy addresses observed by Go. Overwrite forwarded host/proto and handle forwarded-for correctly. Allow enough request body size for batches and separately review large archive restores. Never publicly cache admin/API responses. See [domain separation](./domain-separation.md).

## Cloudflare and dual domains

Preserve each HTTPS hostname and forward both to the same service. See [Cloudflare / optimized routing](./cloudflare-deployment.md) for routing, cache rules and diagnostics. Do not expose the service port publicly, rewrite the image Host to admin, or publicly cache the admin origin.
