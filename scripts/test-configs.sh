#!/usr/bin/env bash
# 用当前构建的正式 CLI 验证公开配置样例字段（含内嵌题库配置）；不连接数据库、不启动服务。
set -Eeuo pipefail
umask 077

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
SERVER_BIN=${BYEBYEOCS_SERVER_BIN:-$ROOT/build/bin/byebyeocs}
[[ -x "$SERVER_BIN" ]] || { printf '错误：缺少 %s，先执行 make server\n' "$SERVER_BIN" >&2; exit 1; }

TMP=$(mktemp -d "${TMPDIR:-/tmp}/byebyeocs-config-test.XXXXXXXX")
trap 'rm -rf -- "$TMP"' EXIT
mkdir -p "$TMP/secrets"
cp "$ROOT/configs/server.example.yaml" "$TMP/config.yaml"
cp "$ROOT/configs/tiku.example.json" "$TMP/tiku.json"
head -c 32 /dev/urandom | base64 >"$TMP/secrets/application-v1.key"
head -c 32 /dev/urandom | base64 >"$TMP/secrets/identity.key"
printf '%s\n' 'postgres://user:pass@127.0.0.1:5432/byebyeocs?sslmode=disable' >"$TMP/secrets/database.dsn"
chmod 0600 "$TMP"/secrets/* "$TMP/config.yaml" "$TMP/tiku.json"
"$SERVER_BIN" config check --config "$TMP/config.yaml" >/dev/null
BYEBYEOCS_TIKU_ENABLED=true "$SERVER_BIN" config check --config "$TMP/config.yaml" >/dev/null

printf '公开主服务与内嵌题库配置样例通过正式 CLI 校验。\n'
