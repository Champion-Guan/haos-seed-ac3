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
  for s in dnsmasq seed-ac3-router seed-ac3-panel seed-ac3-mirrors seed-ac3-markers seed-ac3-definst seed-ac3-autoscan seed-ac3-bootcheck seed-ac3-ttyd seed-ac3-router-config seed-ac3-persist seed-ac3-port80 seed-ac3-drivers seed-ac3-doh seed-ac3-proxy seed-ac3-frigate-rec; do
    [ -f "$d/$s.service" ] && ln -sf "../$s.service" "$d/multi-user.target.wants/$s.service"
  done
done

# 1b. 驱动补丁分片合并（仓库内因单文件大小拆成 part1..6，构建树里拼回单补丁）
for d in "$EXT"/board/*/seed-ac3/patches/linux; do
  [ -d "$d" ] || continue
  if ls "$d"/*-part1.patch >/dev/null 2>&1; then
    cat "$d"/*-part*.patch > "$d/0001-net-dsa-rtl837x-community-driver.patch"
    rm -f "$d"/*-part*.patch
  fi
done

# 1c. 版本号跟官方走：UPSTREAM_VERSION 第三段 -> meta VERSION_SUFFIX
#     （18.5.beta1 -> 官方 meta 18.5 + suffix beta1；正式版 18.5 无第三段则清空 suffix）
if [ -f "$REPO/upstream.lock" ]; then
  . "$REPO/upstream.lock"
  suffix=$(echo "${UPSTREAM_VERSION:-}" | cut -d. -f3)
  sed -i "s/^VERSION_SUFFIX=.*/VERSION_SUFFIX=\"$suffix\"/" "$EXT/meta"
  echo "版本: 官方 $UPSTREAM_REF -> 我们 ${UPSTREAM_VERSION:-} (suffix=$suffix)"
fi

# 1d. beta2 预载：Core 真镜像 + 常用加载项镜像预置进 data 分区
#     （Frigate 未预置，首装走国内镜像源），刷机包 xz -9e 极限压缩
if [ -f "$REPO/patches/hassio-preload-beta2.patch" ]; then
  (cd "$OS" && patch -p1 --forward < "$REPO/patches/hassio-preload-beta2.patch" || true)
  cp "$REPO/package/hassio/fetch-extra-image.sh" "$EXT/package/hassio/"
  chmod +x "$EXT/package/hassio/fetch-extra-image.sh"
  # 官方 create-data-partition.sh 把 data.ext4 固定 truncate 1280M 再
  # loop 挂载往里 docker load；beta2 预载 9 件后内容约 1.9GB，
  # ENOSPC 发生在 ext4 镜像内部（/mnt/data/docker/containerd），
  # 与 runner 磁盘无关，清理 runner 无效（run #15/#16 两次坐实）。
  # 本地原生构建用的替代脚本是动态 sizing，所以本地能过、CI 不能。
  # 放大到 4096M（ingest 临时双份 blob 也有余量）；脚本结尾
  # resize2fs -M 会缩回最小尺寸，最终镜像体积不受影响。
  sed -i 's/truncate --size="1280M"/truncate --size="4096M"/' \
    "$EXT/package/hassio/create-data-partition.sh"
  grep -q 'truncate --size="4096M"' \
    "$EXT/package/hassio/create-data-partition.sh" || {
    echo "错误: data 分区尺寸补丁未生效（上游脚本可能已改）" >&2; exit 1; }
  echo "data 分区构建尺寸: 1280M -> 4096M（结尾 resize2fs -M 缩回）"
fi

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
