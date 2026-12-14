# Environment and settings

The binary reads process environment, not .env automatically. Docker Compose can pass explicit variables.

| Variable | Purpose |
| --- | --- |
| DATA_DIR | Optional override; defaults to ./data, /data in Docker; no setting required |
| PORT | 6892 by default |
| TRUSTED_PROXY_CIDRS | Explicit trusted proxy IPs/CIDRs, comma separated; empty trusts no forwarding headers |
| SITE_BASE_URL | Optional fallback site origin |
| SETUP_TOKEN | Optional provisioning guard; requires X-Setup-Token on POST /api/setup, so normal web setup cannot be used |

No global API_UPLOAD_TOKEN, ADMIN_SECRET, NUXT_* runtime settings, legacy path switches or DEV_BYPASS_ACCESS. TRUST_PROXY=true alone grants no trust.

Admin settings control upload limits (maximum 10 MiB per image and 10 images), formats, rate limits, original/WebP/smart compression, quality, deduplication, EXIF removal, trash, retention, verification (slider/Turnstile/Cap), domains and storage. The slider is not strong bot protection. New image paths always include year/month. Secrets are encrypted in SQLite.
