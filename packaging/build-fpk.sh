#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
arch=${1:?usage: build-fpk.sh amd64|arm64 [--nosign]}
case "$arch" in amd64) platform=x86;; arm64) platform=arm;; *) exit 2;; esac
version=$(node -p "require('./package.json').version")
archive="$root/dist-v2/pichost-$version-linux-$arch.tar.gz"
test -f "$archive"
command -v fnpack >/dev/null
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
cd "$temp"
fnpack create pichost-v2
cd pichost-v2
mkdir -p app/bin
tar -xzf "$archive" -C app/bin pichost
chmod 755 app/bin/pichost
install -m 755 "$root/packaging/fnos/main" cmd/main
cat > manifest <<EOF
appname=pichost-v2
version=$version
display_name=PicHost v2
desc=Go image hosting service (new installation)
platform=$platform
maintainer=O96u
maintainer_url=https://github.com/O96u/PicHost
service_port=6893
desktop_uidir=ui
desktop_applaunchname=pichost-v2.main
EOF
printf '%s\n' '{"defaults":{"run-as":"package"}}' > config/privilege
printf '%s\n' '{}' > config/resource
mkdir -p app/ui/images
cp ICON.PNG app/ui/images/icon_64.png
cp ICON_256.PNG app/ui/images/icon_256.png
printf '%s\n' '{".url":{"pichost-v2.main":{"title":"PicHost v2","icon":"images/icon_{0}.png","type":"url","protocol":"http","port":"6893","url":"/","allUsers":false}}}' > app/ui/config
# No application signing credentials in the repository. Default is signed; explicit --nosign for local tests only.
case "${2:-}" in '') fnpack build;; --nosign) fnpack build --nosign;; *) exit 2;; esac
test -s pichost-v2.fpk
cp pichost-v2.fpk "$root/dist-v2/pichost-v2-$version-$arch.fpk"
