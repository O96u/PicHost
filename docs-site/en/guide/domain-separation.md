# Dual-domain deployment

One PicHost instance and one internal port (6892 by default) serve two independently proxied origins. In Settings → Domains & proxy, enter two distinct public HTTP(S) origins without subpaths and enable isolation.

| Origin | Purpose |
| --- | --- |
| https://admin.example.com | UI, login, API, PicGo and Twikoo/EasyImage uploads |
| https://img.example.com | Originals, thumbnails and preserved legacy links |

When enabled, image requests on the admin host, UI/API (including startup status once ready) on the image host, and unknown hosts return 404. A restricted direct-loopback health probe is allowed. During startup/migration only a generic status page without site data is available.

## Reverse proxy

Use two HTTPS virtual hosts, each forwarding to the same service. Example location fragment (adjust host port):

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

The same applies to Caddy, NPM and Lucky. Preserve each original host, overwrite forwarded headers, and trust only actual proxy IPs/CIDRs. For TLS termination without trusted forwarded headers, an explicitly configured HTTPS admin URL with the same preserved Host can establish the correct browser origin and secure cookie behavior; real client IP still needs trusted proxy configuration. See [reverse proxy](./reverse-proxy.md).

## Save and recover

Check DNS, TLS and both proxy routes before enabling isolation. Disabling isolation retains both URLs. Clear the fields if automatic URL detection is desired.

If locked out, first restrict access to a trusted management network and back up data, then run:

```sh
docker exec pichost pichost clear-domains
```

Replace the first pichost with the container name. Native: `pichost clear-domains DATA_DIRECTORY`. This modifies only current domain settings, never initializes or migrates a database, and rejects ambiguous layouts. Review any SITE_BASE_URL environment fallback. Reconfigure from the correct admin origin before reopening public access.

In-place legacy migrations restore isolation from two distinct legacy hosts. Already migrated previews are not silently changed; review the settings. Historical archive imports do not enable isolation automatically. New images use date-based paths, and indexed old links remain compatible.

Verify admin UI/API success, admin image denial, image host originals/thumbnails/legacy links, image host UI/API denial, unknown-host denial and uploaded URLs pointing to the image host. Referer protection allows direct requests without Referer, allows both configured origins, and checks other hosts against the exact allowlist. Protected responses are not share-cacheable. See [Cloudflare / optimized routing](./cloudflare-deployment.md).
