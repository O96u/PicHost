#!/usr/bin/env bash
set -euo pipefail
bin=$(realpath "$1")
dir=$(mktemp -d)
pid=
cleanup() {
  if [[ -n "$pid" ]]; then kill -TERM "$pid" 2>/dev/null || true; wait "$pid" || true; fi
  rm -rf "$dir"
}
trap cleanup EXIT
export DATA_DIR="$dir/data" PORT=16892
"$bin" >"$dir/server.log" 2>&1 &
pid=$!
base=http://127.0.0.1:$PORT
for i in $(seq 1 30); do curl -fsS "$base/api/health" && break; sleep 1; done
curl -fsS "$base/api/health"
echo
sleep 3
echo "architecture: $(uname -m)"
echo "binary bytes: $(stat -c %s "$bin")"
grep -E '^(VmRSS|VmHWM|Threads):' "/proc/$pid/status"
curl -fsS "$base/" >"$dir/index.html"
grep -q '_nuxt' "$dir/index.html"
curl -fsS "$base/api" >"$dir/api-page.html"
grep -q '_nuxt' "$dir/api-page.html"
curl -fsS "$base/api/auth/status"
echo
curl -fsS -c "$dir/cookies" -H 'Content-Type: application/json' -d '{"username":"acceptance","password":"test-password-123"}' "$base/api/setup"
echo
curl -fsS -b "$dir/cookies" "$base/api/admin/runtime"
echo
grep -E '^(VmRSS|VmHWM|Threads):' "/proc/$pid/status"
kill -TERM "$pid"
wait "$pid"
pid=
# Restart and verify durable account state.
"$bin" >"$dir/server.log" 2>&1 &
pid=$!
for i in $(seq 1 30); do curl -fsS "$base/api/health" >/dev/null && break; sleep 1; done
curl -fsS -b "$dir/cookies" "$base/api/auth/me"
echo
