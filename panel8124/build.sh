#!/bin/sh
# Cross-compile the 8124 panel (static aarch64) to ./panel8124-arm64.
# Uses system Go (CI runner / dev machine); falls back to the HAOS build
# tree's host Go for the local native-build layout (../haos/...).
# Installing into rootfs-overlay is the caller's job (scripts/apply-overlay.sh);
# for the local layout we also install into ../haos/... when it exists.
set -eu
cd "$(dirname "$0")"
if command -v go >/dev/null 2>&1; then
  GO=go
elif [ -x ../haos/output/host/bin/go ]; then
  GO=../haos/output/host/bin/go
else
  echo "未找到 go：请安装 Go 工具链" >&2
  exit 1
fi
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -trimpath -ldflags="-s -w" -o panel8124-arm64 .
echo "built: panel8124-arm64 ($(wc -c < panel8124-arm64) bytes)"
DST=../haos/buildroot-external/board/beeconmini/seed-ac3/rootfs-overlay/usr/lib/seed-ac3
if [ -d "$DST" ]; then
  cp panel8124-arm64 "$DST/panel8124"
  chmod 755 "$DST/panel8124"
  echo "installed: $DST/panel8124"
fi
