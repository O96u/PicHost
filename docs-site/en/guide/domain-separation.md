# Dual-domain separation

Reverse proxy both hostnames to the same Go instance. Configure distinct HTTPS origins in settings, then enable separation only after checking DNS, certificates, proxy trust and both routes.

The site host serves management and API; the image host serves /images/ and /thumb/images/. Unknown and incorrect hosts are rejected. Referer checks use exact hostnames and permit missing Referer; protected responses are not publicly cached. S3 public redirect switches to proxy when protection is enabled; external bucket URLs and already cached content remain outside application control.

No clear-domains CLI. Back up before changing domains.
