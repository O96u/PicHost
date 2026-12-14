#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
arch=${1:?usage: build-fpk.sh x86_64|arm64 [--nosign]}
case "$arch" in amd64|x86_64) arch=amd64; filename_arch=x86_64; platform=x86;; arm64) filename_arch=arm64; platform=arm;; *) exit 2;; esac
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
"$fnpack_bin" create pichost
cd pichost
mkdir -p app/bin
tar -xzf "$archive" -C app/bin pichost
chmod 755 app/bin/pichost
install -m 755 "$root/packaging/fnos/main" cmd/main
description=$(python3 "$root/packaging/fnos/manifest-description.py" "$root/packaging/fnos/description.md")
notes="$root/docs/releases/v$version.md"
case "${FPK_REQUIRE_RELEASE_NOTES:-0}" in
  0) changelog=$(python3 "$root/packaging/fnos/manifest-changelog.py" "$notes");;
  1) changelog=$(python3 "$root/packaging/fnos/manifest-changelog.py" "$notes" --required);;
  *) echo "Invalid FPK_REQUIRE_RELEASE_NOTES" >&2; exit 2;;
esac
cat > manifest <<EOF
appname=pichost
version=$manifest_version
display_name=PicHost图床
desc=$description
changelog=$changelog
platform=$platform
maintainer=muxui
maintainer_url=https://github.com/O96u/PicHost
distributor=muxui
distributor_url=https://github.com/O96u/PicHost
source=thirdparty
ctl_stop=true
service_port=6892
desktop_uidir=ui
desktop_applaunchname=pichost.Application
EOF
printf '%s\n' '{"username":"pichost","groupname":"pichost","defaults":{"run-as":"package"}}' > config/privilege
printf '%s\n' '{}' > config/resource
mkdir -p app/ui/images
cp ICON.PNG app/ui/images/icon_64.png
cp ICON_256.PNG app/ui/images/icon_256.png
printf '%s\n' '{".url":{"pichost.Application":{"title":"PicHost图床","icon":"images/icon_{0}.png","type":"url","protocol":"http","port":"6892","url":"/","allUsers":false}}}' > app/ui/config
# No application signing credentials in the repository. Default is signed; explicit --nosign for local tests only.
case "${2:-}" in
  '')
    : "${FPK_KEY_FILE:?Provide developer key}" "${FPK_CERT_FILE:?Provide developer certificate}"
    [[ "$FPK_KEY_FILE" == /* && "$FPK_CERT_FILE" == /* ]] || { echo "Signing files must use absolute paths" >&2; exit 1; }
    bash "$root/packaging/fnos/check-signing-material.sh" "$FPK_KEY_FILE" "$FPK_CERT_FILE"
    "$fnpack_bin" build --key "$FPK_KEY_FILE" --cert "$FPK_CERT_FILE";;
  --nosign) "$fnpack_bin" build --nosign;;
  *) exit 2;;
esac
test -s pichost.fpk
suffix=""; if [[ "${2:-}" == --nosign ]]; then suffix=-unsigned; fi
python3 "$root/packaging/fnos/verify-fpk.py" pichost.fpk "$arch" "$platform" "$manifest_version" app/bin/pichost "$description" "$changelog"
cp pichost.fpk "$root/dist-v2/pichost_${version}_${filename_arch}${suffix}.fpk"
