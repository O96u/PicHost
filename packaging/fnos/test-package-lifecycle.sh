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
assert_ipv4_only() {
  python3 - "$1" <<'PY'
import pathlib, socket, sys
port = int(sys.argv[1])
with socket.create_connection(("127.0.0.1", port), timeout=2):
    pass
for table in ("tcp", "tcp6"):
    path = pathlib.Path("/proc/net") / table
    if not path.exists():
        if table == "tcp6":
            continue
        raise AssertionError("missing IPv4 socket table")
    matches = [line for line in path.read_text().splitlines()[1:]
               if int(line.split()[1].split(":")[1], 16) == port and line.split()[3] == "0A"]
    assert bool(matches) == (table == "tcp"), (table, matches)
PY
}
trap 'cat "$TRIM_PKGVAR/pichost.log" 2>/dev/null || true; bash "$cmd/main" stop || true; rm -rf "$root"' EXIT
"$cmd/install_init"
wizard_admin_username=admin wizard_admin_password=ci-test-password wizard_admin_password_confirm=ci-test-password wizard_admin_port=16892 wizard_allow_registration=yes "$cmd/install_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16892
"$cmd/main" start
"$cmd/main" status
curl -fsS http://127.0.0.1:16892/api/health
assert_ipv4_only 16892
test -s "$TRIM_PKGVAR/pichost.log"
curl -fsS http://127.0.0.1:16892/api/auth/status | jq -e '.initialized and .allowRegistration'
python3 - "$TRIM_PKGVAR/data/current/pichost-v2.db" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    user,role,hashed=db.execute("SELECT username,role,password_hash FROM users").fetchone()
    assert user=="admin" and role=="admin" and "ci-test-password" not in hashed
    assert db.execute("SELECT value FROM settings WHERE key='allow_registration'").fetchone()==("true",)
PY
wizard_admin_port=16892 "$cmd/config_callback"
# Callback may precede the system-managed restart.
if "$cmd/main" status; then echo "Config did not stop the service"; exit 1; fi
"$cmd/main" start
"$cmd/main" stop
if "$cmd/main" status; then exit 1; fi
test -s "$TRIM_PKGVAR/data/current/pichost-v2.db"
echo sentinel > "$TRIM_PKGVAR/data/current/test-retained"
wizard_admin_username=replacement wizard_admin_password=other-ci-password wizard_admin_password_confirm=other-ci-password wizard_admin_port=6892 wizard_allow_registration=no "$cmd/install_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16892
python3 - "$TRIM_PKGVAR/data/current/pichost-v2.db" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("SELECT username FROM users").fetchall()==[("admin",)]
    assert db.execute("SELECT value FROM settings WHERE key='allow_registration'").fetchone()==("true",)
PY
wizard_admin_port=16893 "$cmd/config_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16893
"$cmd/main" start
curl -fsS http://127.0.0.1:16893/api/health
assert_ipv4_only 16893
"$cmd/main" stop
if TRIM_OLD_APPVER=1.4.5 "$cmd/upgrade_init"; then echo "v1 upgrade must fail"; exit 1; fi
TRIM_OLD_APPVER=2.0.0-5 "$cmd/upgrade_init"
cp "$root/package/app.tgz" "$root/upgrade.tgz"
tar -xf "$root/upgrade.tgz" -C "$TRIM_APPDEST"
"$cmd/upgrade_callback"
python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))[".url"]["pichost.Application"]["port"]=="16893"' "$TRIM_APPDEST/ui/config"
test "$(cat "$TRIM_PKGVAR/data/current/test-retained")" = sentinel
"$cmd/main" start
curl -fsS http://127.0.0.1:16893/api/health
assert_ipv4_only 16893
"$cmd/main" stop
# Recover through the real callback, including while the app is running.
if wizard_recovery_operation=admin "$cmd/config_callback"; then
  echo "Recovery without a password must fail"; exit 1
fi
"$cmd/main" start
wizard_recovery_operation=login "$cmd/config_callback"
if "$cmd/main" status; then echo "Recovery did not stop the service"; exit 1; fi
wizard_recovery_operation=admin wizard_recovery_rename=recovered wizard_recovery_new_password=recovery-ci-password wizard_recovery_repeat_password=recovery-ci-password wizard_admin_port=6892 "$cmd/config_callback"
test "$(cat "$TRIM_PKGETC/pichost.port")" = 16893
# A persisted action with empty or stale fields must not repeat a reset.
wizard_recovery_operation=admin "$cmd/config_callback"
python3 - "$TRIM_PKGVAR/data/current/pichost-v2.db" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("SELECT id,username,role FROM users").fetchall()==[(1,"recovered","admin")]
    assert db.execute("SELECT value FROM settings WHERE key='allow_registration'").fetchone()==("true",)
PY
wizard_recovery_operation=domains "$cmd/config_callback"
wizard_recovery_operation=none wizard_admin_port=16893 "$cmd/config_callback"
test ! -e "$TRIM_PKGETC/pichost.recovery"
test "$(cat "$TRIM_PKGVAR/data/current/test-retained")" = sentinel
"$cmd/main" start
curl -fsS http://127.0.0.1:16893/api/health
assert_ipv4_only 16893
"$cmd/main" stop
wizard_delete_data=no "$cmd/uninstall_init"
"$cmd/uninstall_callback"
test "$(cat "$TRIM_PKGVAR/data/current/test-retained")" = sentinel
# Actual deletion is deliberately blocked outside fnOS private paths.
if wizard_delete_data=yes "$cmd/uninstall_init"; then echo "Non-fnOS purge must fail"; exit 1; fi
test "$(cat "$TRIM_PKGVAR/data/current/test-retained")" = sentinel
echo "Native FPK install/config/start/stop/upgrade/keep-data simulation passed."
