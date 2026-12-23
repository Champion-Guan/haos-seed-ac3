#!/bin/sh
# 把本仓库增量层应用到官方 operating-system 源码树。
# 用法: apply-overlay.sh <operating-system目录>
set -eu
REPO=$(cd "$(dirname "$0")/.." && pwd)
OS=${1:?usage: apply-overlay.sh <operating-system-dir>}
EXT="$OS/buildroot-external"
[ -d "$EXT/board" ] || { echo "不是 operating-system 源码树: $OS" >&2; exit 1; }

# 1. board 目录与 defconfig（增量层主体）
cp -r "$REPO/boards/." "$EXT/board/"
cp "$REPO"/configs/*_defconfig "$EXT/configs/"
# snapshot/zip 导入不保留执行位，board 脚本在此补 +x（构建系统直接执行它们）
find "$EXT/board" -name "*.sh" -exec chmod +x {} +
# systemd enable 链接不入库（snapshot 导入不支持 symlink），在此重建
for d in "$EXT"/board/*/seed-ac3/rootfs-overlay/etc/systemd/system; do
  [ -d "$d" ] || continue
  mkdir -p "$d/multi-user.target.wants"
  for s in dnsmasq seed-ac3-router seed-ac3-panel seed-ac3-mirrors seed-ac3-markers seed-ac3-definst seed-ac3-autoscan seed-ac3-bootcheck seed-ac3-ttyd seed-ac3-router-config seed-ac3-persist seed-ac3-port80 seed-ac3-drivers; do
    [ -f "$d/$s.service" ] && ln -sf "../$s.service" "$d/multi-user.target.wants/$s.service"
  done
done

# 2. 编译 8124 面板并放入各 board 的 rootfs-overlay
#    （面板二进制不入库，构建时从源码生成）
if command -v go >/dev/null 2>&1; then
  (cd "$REPO/panel8124" && sh build.sh)
  for d in "$EXT"/board/*/seed-ac3; do
    [ -d "$d" ] || continue
    mkdir -p "$d/rootfs-overlay/usr/lib/seed-ac3"
    cp "$REPO/panel8124/panel8124-arm64" "$d/rootfs-overlay/usr/lib/seed-ac3/panel8124"
    chmod +x "$d/rootfs-overlay/usr/lib/seed-ac3/panel8124"
  done
else
  echo "警告: 未找到 go，面板未编译（镜像将缺 8124 面板）" >&2
fi

# 3. 一致性检查：defconfig 引用的 board 路径必须存在，缺失即失败，
#    避免上游 rebase 后静默产出坏镜像。
fail=0
for cfg in "$REPO"/configs/*_defconfig; do
  for p in $(grep -o 'board/[A-Za-z0-9_./-]*' "$cfg" | sort -u); do
    # 去掉文件名部分，只验目录
    dir=$(dirname "$p")
    if [ ! -d "$EXT/$dir" ]; then
      echo "缺失: $cfg 引用 $dir" >&2; fail=1
    fi
  done
done
[ "$fail" = 0 ] || exit 1
echo "overlay 应用完成"
