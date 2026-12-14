#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$(mktemp -d)
export TRIM_APPNAME=pichost TRIM_APPDEST="$root/target" TRIM_PKGVAR="$root/var" TRIM_PKGETC="$root/etc" TRIM_SERVICE_PORT=6892
mkdir -p "$TRIM_APPDEST" "$TRIM_PKGVAR" "$TRIM_PKGETC" "$root/package"
archive=$(find dist-v2 -name '*_x86_64-unsigned.fpk' -print -quit)
test -n "$archive"
tar -xf "$archive" -C "$root/package"
tar -xf "$root/package/app.tgz" -C "$TRIM_APPDEST"
cmd="$root/package/cmd"
trap 'cat "$TRIM_PKGVAR/pichost.log" 2>/dev/null || true; bash "$cmd/main" stop || true; rm -rf "$root"' EXIT
"$cmd/install_init"
wizard_admin_port=16892 "$cmd/install_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16892
"$cmd/main" start
"$cmd/main" status
curl -fsS http://127.0.0.1:16892/api/health
if wizard_admin_port=16893 "$cmd/config_callback"; then echo "Running config change must fail"; exit 1; fi
"$cmd/main" stop
if "$cmd/main" status; then exit 1; fi
test -s "$TRIM_PKGVAR/data-v2/pichost-v2.db"
echo sentinel > "$TRIM_PKGVAR/data-v2/test-retained"
wizard_admin_port=16893 "$cmd/config_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16893
"$cmd/main" start
curl -fsS http://127.0.0.1:16893/api/health
"$cmd/main" stop
if TRIM_OLD_APPVER=1.4.5 "$cmd/upgrade_init"; then echo "v1 upgrade must fail"; exit 1; fi
TRIM_OLD_APPVER=2.0.0-5 "$cmd/upgrade_init"
cp "$root/package/app.tgz" "$root/upgrade.tgz"
tar -xf "$root/upgrade.tgz" -C "$TRIM_APPDEST"
"$cmd/upgrade_callback"
python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))[".url"]["pichost.Application"]["port"]=="16893"' "$TRIM_APPDEST/ui/config"
test "$(cat "$TRIM_PKGVAR/data-v2/test-retained")" = sentinel
"$cmd/main" start
curl -fsS http://127.0.0.1:16893/api/health
"$cmd/main" stop
wizard_delete_data=no "$cmd/uninstall_init"
"$cmd/uninstall_callback"
test "$(cat "$TRIM_PKGVAR/data-v2/test-retained")" = sentinel
# Actual deletion is deliberately blocked outside fnOS private paths.
if wizard_delete_data=yes "$cmd/uninstall_init"; then echo "Non-fnOS purge must fail"; exit 1; fi
test "$(cat "$TRIM_PKGVAR/data-v2/test-retained")" = sentinel
echo "Native FPK install/config/start/stop/upgrade/keep-data simulation passed."
