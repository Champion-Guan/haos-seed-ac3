#!/bin/bash
# SEED AC3 rootfs post-build fixups.
# Buildroot overlay rsync uses --chmod=u=rwX,go=rX, which makes NM
# keyfiles 0644; NetworkManager refuses to load keyfiles that are
# not 0600 root:root. Fix permissions here (post-build runs after
# overlay copy in target-finalize).
set -e
TARGET_DIR="$1"
BOARD_DIR="$2"
NM_DIR="${TARGET_DIR}/etc/NetworkManager/system-connections"
if [ -d "${NM_DIR}" ]; then
    chmod 700 "${NM_DIR}"
    for f in "${NM_DIR}"/*.nmconnection; do
        [ -e "$f" ] || continue
        chmod 600 "$f"
    done
fi

# dev4: root persistence placeholders (bind targets for
# seed-ac3-persist.service) must not be world-readable.
for f in .gitconfig .bash_history; do
    [ -e "${TARGET_DIR}/root/${f}" ] && chmod 600 "${TARGET_DIR}/root/${f}"
done
for d in .config .vim; do
    [ -d "${TARGET_DIR}/root/${d}" ] && chmod 700 "${TARGET_DIR}/root/${d}"
done
chmod +x "${TARGET_DIR}/usr/lib/seed-ac3/apply-persist.sh" \
         "${TARGET_DIR}/usr/lib/seed-ac3/load-drivers.sh" \
         "${TARGET_DIR}/usr/lib/seed-ac3/mount-frigate-rec.sh" 2>/dev/null || true

# dev4: os-release build metadata. HAOS post-build.sh (runs before
# this script, see BR2_ROOTFS_POST_BUILD_SCRIPT order) writes the
# standard fields including VERSION_ID; we only append SEED_AC3_*
# extension fields, which os-release parsers ignore if unknown, so
# HAOS/Supervisor version parsing is unaffected.
OS_RELEASE="${TARGET_DIR}/usr/lib/os-release"
if [ -f "${OS_RELEASE}" ] && ! grep -q '^SEED_AC3_BUILD_DATE=' "${OS_RELEASE}"; then
    # Actual build time, passed in by native-build.sh: post-build
    # runs under buildroot faketime (SOURCE_DATE_EPOCH = buildroot
    # git commit date), so `date` here is not the build date.
    BUILD_DATE="${SEED_AC3_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
    # Zone must match the boot marker factory value (seed-ac3.txt).
    ZONE=$(sed -n 's/^zone=//p' "${BOARD_DIR}/seed-ac3.txt" 2>/dev/null | head -n1)
    [ -n "${ZONE}" ] || ZONE="cn"
    # Git state of the HAOS tree (board dir is
    # <haos>/buildroot-external/board/beeconmini/seed-ac3).
    HAOS_DIR=$(cd "${BOARD_DIR}/../../../.." 2>/dev/null && pwd)
    GIT_DESC="unknown"
    if [ -n "${HAOS_DIR}" ] && git -C "${HAOS_DIR}" rev-parse --short HEAD >/dev/null 2>&1; then
        GIT_DESC=$(git -C "${HAOS_DIR}" rev-parse --short HEAD)
        if [ -n "$(git -C "${HAOS_DIR}" status --porcelain 2>/dev/null | head -n1)" ]; then
            GIT_DESC="${GIT_DESC}-dirty"
        fi
    fi
    {
        echo "SEED_AC3_BUILD_DATE=\"${BUILD_DATE}\""
        echo "SEED_AC3_GIT=\"${GIT_DESC}\""
        echo "SEED_AC3_ZONE=\"${ZONE}\""
    } >> "${OS_RELEASE}"
fi

# systemd 直接执行的 overlay 脚本补执行位（源码导入可能丢 file mode）
for s in apply-mirrors.sh apply-persist.sh load-drivers.sh start-ttyd.sh; do
    [ -f "${TARGET_DIR}/usr/lib/seed-ac3/${s}" ] && chmod 755 "${TARGET_DIR}/usr/lib/seed-ac3/${s}"
done
