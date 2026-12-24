#!/bin/sh
# 本地构建：checkout 官方 HAOS 锁定版本 → 应用增量层 → 官方 Docker 构建。
# 用法: build.sh [board]   默认 seed-ac3（defconfig 名 seed_ac3）
set -eu
# CI 诊断：打印每条命令，失败时能定位到具体命令
[ -n "${CI:-}" ] && set -x
REPO=$(cd "$(dirname "$0")/.." && pwd)
BOARD=${1:-seed-ac3}
DEFCONFIG=$(echo "$BOARD" | tr '-' '_')
. "$REPO/upstream.lock"
WORK="$REPO/work"; OS="$WORK/operating-system"
mkdir -p "$WORK" "$REPO/out"
# enter.sh 把 $CACHE_DIR 挂到容器 /cache（defconfig 的 DL/CCACHE 在其下）。
# 固定到仓库内 .cache：CI 可缓存、本地不污染 HOME、路径可写。
export CACHE_DIR="${CACHE_DIR:-$REPO/.cache}"
mkdir -p "$CACHE_DIR/dl" "$CACHE_DIR/cc"

if [ ! -d "$OS/.git" ]; then
  git clone --filter=blob:none "$UPSTREAM_REPO" "$OS"
fi
git -C "$OS" fetch --tags origin
git -C "$OS" checkout --force "$UPSTREAM_REF"
git -C "$OS" submodule update --init --depth 1 buildroot

sh "$REPO/scripts/apply-overlay.sh" "$OS"

# RAUC 签名：官方 rauc.sh 只认容器 /build（即源码树根）下的
# key.pem / cert.pem，找不到就现生成一次性自签钥匙——那样每版镜像
# keyring 只认自己那把，下一版 .raucb OTA 验签过不了，只能全量重刷。
# CI 由 Secrets 注入 RAUC_KEY / RAUC_CERT 环境变量（文件路径），
# 进容器前必须复制到源码树根，见 docs/ota.md。
# 官方脚本不支持 intermediate 证书链，RAUC_INTERMEDIATE 暂不传递。
if [ -n "${RAUC_KEY:-}" ] && [ -n "${RAUC_CERT:-}" ]; then
  [ -f "$RAUC_KEY" ] || { echo "ERROR: RAUC_KEY 指向的文件不存在: $RAUC_KEY" >&2; exit 1; }
  [ -f "$RAUC_CERT" ] || { echo "ERROR: RAUC_CERT 指向的文件不存在: $RAUC_CERT" >&2; exit 1; }
  cp "$RAUC_KEY" "$OS/key.pem"
  cp "$RAUC_CERT" "$OS/cert.pem"
  chmod 600 "$OS/key.pem"
  echo "RAUC: 已注入长期签名密钥（key.pem/cert.pem -> 源码树根）"
elif [ -n "${RAUC_KEY:-}" ] || [ -n "${RAUC_CERT:-}" ]; then
  echo "ERROR: RAUC_KEY 与 RAUC_CERT 必须同时设置" >&2
  exit 1
else
  # 无注入密钥：清掉源码树根可能残留的旧钥匙，避免误用上一版的；
  # 官方脚本将现生成一次性自签钥匙，本版 OTA 链不连续。
  rm -f "$OS/key.pem" "$OS/cert.pem"
  echo "WARNING: 未注入 RAUC_KEY/RAUC_CERT，将使用一次性自签开发钥匙；" >&2
  echo "WARNING: 本版镜像只能全量刷机，下一版 .raucb OTA 验签将失败。" >&2
  echo "WARNING: 正式发布前请配置 GitHub Secrets，见 docs/ota.md。" >&2
fi
cd "$OS"
# CI 磁盘诊断：beta2 预载后峰值大增，失败时日志要能看出是否 ENOSPC
[ -n "${CI:-}" ] && df -h . "$CACHE_DIR" || true
./scripts/enter.sh make "${DEFCONFIG}_defconfig"
./scripts/enter.sh make
[ -n "${CI:-}" ] && df -h . "$CACHE_DIR" || true

# 收集产物：CI 用 mv 不复制（img.xz 2.1GB，复制再占一份盘）；
# 本地保留原件供增量构建核查。
if [ -n "${CI:-}" ]; then
  find output/images -maxdepth 1 \( -name '*.img.xz' -o -name '*.raucb' \) \
    -exec mv {} "$REPO/out/" \;
  # 释放中间产物，给 upload-artifact / Release 上传留盘
  rm -f output/images/data.ext4 output/images/overlay.ext4 \
    output/images/rootfs.erofs output/images/kernel.img
  df -h .
else
  find output/images -maxdepth 1 \( -name '*.img.xz' -o -name '*.raucb' \) \
    -exec cp {} "$REPO/out/" \;
fi
(cd "$REPO/out" && sha256sum *.img.xz *.raucb > SHA256SUMS 2>/dev/null || true)
python3 "$REPO/scripts/make-version-json.py" \
  --version "$UPSTREAM_VERSION" --board "$BOARD" --out "$REPO/out/stable.json"
echo "产物在 $REPO/out/"
ls -lh "$REPO/out/"
