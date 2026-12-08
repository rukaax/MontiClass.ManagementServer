#!/bin/sh
# 一键启动（开发/生产都适用）
#   bash dev.sh            构建缺失时自动构建前端，然后启动
#   bash dev.sh --no-build 跳过前端构建
set -e
ROOT=$(cd "$(dirname "$0")" && pwd)
cd "$ROOT/backend"

if [ ! -f "$ROOT/frontend/dist/index.html" ] && [ "$1" != "--no-build" ]; then
  echo "前端产物缺失，正在构建…"
  (cd "$ROOT/frontend" && pnpm build)
fi

if command -v go >/dev/null 2>&1; then
  echo "使用 go run 启动（开发模式）"
  exec go run ./cmd/server
fi

case "$(uname -m)" in
  aarch64|arm64) A=arm64 ;;
  x86_64|amd64)  A=amd64 ;;
  *) A="" ;;
esac
for B in "./mc-server-$A" "./build/mc-server-$A" "./mc-server"; do
  if [ -x "$B" ]; then
    echo "使用预编译二进制启动: $B"
    exec "$B"
  fi
done

echo "既没有 go，也没找到 mc-server-$A"
exit 1
