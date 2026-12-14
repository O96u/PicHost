# Cloudflare / optimized routing

## Recommended topology

Run the Go service on a NAS, Docker host or VPS. Cloudflare DNS proxying, optimized routes, reverse proxies and R2 are separate features.

```text
admin.example.com → Cloudflare edge / optimized path → admin Host → reverse proxy → PicHost
img.example.com   → Cloudflare edge / optimized path → img Host   → reverse proxy → PicHost
```

Use valid DNS and certificates for both public origins. For standard orange-cloud DNS use Proxied and Full (strict) TLS with a valid origin certificate. Optimized IPs/CNAMEs change the network path, not hostname identity; routing and certificates must still match the actual requested hostname. Not every Cloudflare IP/CNAME is valid for arbitrary domains. Preserve each host and configure both HTTPS origins in Settings. See [dual domains](./domain-separation.md).

Restrict access to the application port. For origins reachable only through orange-cloud proxying, restrict ingress to [Cloudflare networks](https://www.cloudflare.com/ips/); account separately for tunnels or other proxies.

## Trusted forwarding

Overwrite forwarded host/proto and sanitize the client IP chain at the proxy. TRUSTED_PROXY_CIDRS must match the actual trusted peer addresses and other trusted hops in the X-Forwarded-For chain; do not trust all networks or arbitrary CF-Connecting-IP headers from public clients. Without a trusted proxy the application ignores forwarding headers and IP rate limits can aggregate at the proxy address.

## Cache and hotlink protection

| Scope | Cache rule |
| --- | --- |
| Admin host | Bypass cache |
| Image host originals/thumbnails | Respect origin Cache-Control |
| Referer-protected image host | Bypass cache; do not rely on Vary: Referer |
| 403 / 404 / 503 | Do not force edge TTL |

Non-image and error responses use no-store. Protected images additionally send Cloudflare-CDN-Cache-Control: no-store. Do not force Cache Everything or override origin cache-control. Purge previously cached objects when changing domains, access policies or deletion behavior. Browser caches and public object-store URLs cannot be retroactively controlled. If immediate trash/deletion visibility is required, bypass image caching.

See official [Cache Rules](https://developers.cloudflare.com/cache/how-to/cache-rules/settings/) and [Origin Cache Control](https://developers.cloudflare.com/cache/concepts/cache-control/).

## Workers and Pages

The Go application cannot run directly as a Worker. For edge processing before an existing proxied origin, prefer [Worker Routes](https://developers.cloudflare.com/workers/configuration/routing/routes/) on the actual domains. Preserve original Host and restrict paths. Never forward the image host to the admin host or expose a whole-site workers.dev/pages.dev proxy: the application cannot reconstruct hostname identity lost upstream.

## Validation

Check admin UI/login/API, image host UI/API denial (404), existing image and thumbnail delivery, admin-host image denial (404), third-host denial, legacy links and PicGo/Twikoo returned image URLs. With Referer protection enabled an unlisted Referer should return 403 and protected requests should not be shared-cache HITs. Inspect CF-Cache-Status, Cache-Control and final origin Host. Actual Cloudflare account/routing/certificates remain deployment-specific and require live testing.

## R2 and separate implementation

Configure R2 using S3-compatible storage: endpoint https://ACCOUNT_ID.r2.cloudflarestorage.com, region auto, bucket and restricted credentials. Public bucket URLs bypass application access controls; use application proxy serving if those controls are required. Live R2 validation remains pending.

The [cloudflare branch](https://github.com/O96u/PicHost/tree/cloudflare) is a separate Workers implementation with incompatible data.
