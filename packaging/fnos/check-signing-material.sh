#!/usr/bin/env bash
# Local preflight only. Never signs a package or asserts platform trust.
set -euo pipefail
key="${1:?usage: check-signing-material.sh KEY CERT}"
cert="${2:?usage: check-signing-material.sh KEY CERT}"
[[ -s "$key" && -s "$cert" ]] || { echo "Missing developer key or certificate" >&2; exit 1; }
# Restrict private key access; don't expose it in output.
[[ "$(stat -c '%a' "$key")" =~ ^[0-7]00$ ]] || { echo "Private key must not grant group/other access (chmod 600)" >&2; exit 1; }
openssl x509 -in "$cert" -noout -checkend 0 >/dev/null || { echo "Certificate is expired or unreadable" >&2; exit 1; }
# Check not-before as well as not-after. Linux/GNU date is the CI target.
start="$(openssl x509 -in "$cert" -noout -startdate)"
(( $(date -u -d "${start#notBefore=}" +%s) <= $(date -u +%s) )) || { echo "Certificate is not yet valid" >&2; exit 1; }
key_hash="$(openssl pkey -in "$key" -passin pass: -pubout -outform DER | sha256sum)"
cert_hash="$(openssl x509 -in "$cert" -pubkey -noout | openssl pkey -pubin -outform DER | sha256sum)"
[[ "$key_hash" == "$cert_hash" ]] || { echo "Developer certificate and key do not match" >&2; exit 1; }
echo "Developer certificate/key match and validity dates pass; platform trust and package signature are not verified."
