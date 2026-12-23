#!/bin/bash
# Cross-compile the 8124 panel (static aarch64) and install into the
# board rootfs-overlay. Uses the HAOS build tree's host Go.
set -e
cd "$(dirname "$0")"
GO=../haos/output/host/bin/go
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -trimpath -ldflags="-s -w" -o panel8124-arm64 .
DST=../haos/buildroot-external/board/beeconmini/seed-ac3/rootfs-overlay/usr/lib/seed-ac3
mkdir -p "$DST"
cp panel8124-arm64 "$DST/panel8124"
chmod 755 "$DST/panel8124"
echo "installed: $DST/panel8124 ($(stat -c%s "$DST/panel8124") bytes)"
