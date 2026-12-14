#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
test -s .output/public/index.html
test -d .output/public/_nuxt
version=$(node -p "require('./package.json').version")
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
cp -R backend/. "$temp/"
rm -rf "$temp/web"
mkdir -p "$temp/web" "$root/dist-v2"
cp -R .output/public/. "$temp/web/"
for arch in amd64 arm64; do
  stage="$temp/stage-$arch"
  mkdir -p "$stage"
  (cd "$temp"; GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -mod=readonly -tags nodynamic -trimpath -ldflags="-s -w" -o "$stage/pichost" .)
  cp LICENSE "$stage/"
  tar -C "$stage" -czf "$root/dist-v2/pichost-$version-linux-$arch.tar.gz" pichost LICENSE
done
(cd dist-v2; sha256sum ./*.tar.gz > SHA256SUMS)
