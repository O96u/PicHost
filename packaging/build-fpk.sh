#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
arch=${1:?usage: build-fpk.sh amd64|arm64 [--nosign]}
case "$arch" in amd64) platform=x86;; arm64) platform=arm;; *) exit 2;; esac
version=$(node -p "require('./package.json').version")
numeric='(0|[1-9][0-9]*)'
if [[ "$version" =~ ^$numeric\.$numeric\.$numeric$ ]]; then
  manifest_version="$version"
elif [[ "$version" =~ ^($numeric\.$numeric\.$numeric)-(beta|rc)\.([1-9][0-9]{0,2})$ ]]; then
  core="${BASH_REMATCH[1]}"
  channel="${BASH_REMATCH[5]}"
  serial="${BASH_REMATCH[6]}"
  if [[ "$channel" == rc ]]; then serial=$((1000 + serial)); fi
  manifest_version="$core-$serial"
else
  echo "Unsupported FPK version: $version" >&2
  exit 1
fi
archive="$root/dist-v2/pichost-$version-linux-$arch.tar.gz"
test -f "$archive"
fnpack_bin=$(command -v fnpack)
test -x "$fnpack_bin"
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
cd "$temp"
"$fnpack_bin" create pichost-v2
cd pichost-v2
mkdir -p app/bin
tar -xzf "$archive" -C app/bin pichost
chmod 755 app/bin/pichost
install -m 755 "$root/packaging/fnos/main" cmd/main
cat > manifest <<EOF
appname=pichost-v2
version=$manifest_version
display_name=PicHost v2
desc=Go image hosting service (new installation)
platform=$platform
maintainer=O96u
maintainer_url=https://github.com/O96u/PicHost
source=thirdparty
ctl_stop=true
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
case "${2:-}" in
  '') : "${FPK_KEY_FILE:?Provide developer key}" "${FPK_CERT_FILE:?Provide developer certificate}"; "$fnpack_bin" build --key "$FPK_KEY_FILE" --cert "$FPK_CERT_FILE";;
  --nosign) "$fnpack_bin" build --nosign;;
  *) exit 2;;
esac
test -s pichost-v2.fpk
suffix=""; if [[ "${2:-}" == --nosign ]]; then suffix=-unsigned; fi
cp pichost-v2.fpk "$root/dist-v2/pichost-v2-$version-$arch$suffix.fpk"
