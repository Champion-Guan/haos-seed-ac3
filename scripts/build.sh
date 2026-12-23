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

# RAUC 签名：本地构建可不签名/自签开发证书；CI 由 Secrets 注入
# RAUC_KEY / RAUC_CERT / RAUC_INTERMEDIATE 环境变量，见 docs/ota.md。
cd "$OS"
./scripts/enter.sh make "${DEFCONFIG}_defconfig"
./scripts/enter.sh make

# 收集产物
find output/images -maxdepth 1 \( -name '*.img.xz' -o -name '*.raucb' \) \
  -exec cp {} "$REPO/out/" \;
(cd "$REPO/out" && sha256sum *.img.xz *.raucb > SHA256SUMS 2>/dev/null || true)
python3 "$REPO/scripts/make-version-json.py" \
  --version "$UPSTREAM_VERSION" --board "$BOARD" --out "$REPO/out/stable.json"
echo "产物在 $REPO/out/"
ls -lh "$REPO/out/"
