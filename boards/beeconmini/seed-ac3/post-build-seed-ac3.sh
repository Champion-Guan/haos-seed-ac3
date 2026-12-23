#!/bin/bash
# SEED AC3 rootfs post-build fixups.
# Buildroot overlay rsync uses --chmod=u=rwX,go=rX, which makes NM
# keyfiles 0644; NetworkManager refuses to load keyfiles that are
# not 0600 root:root. Fix permissions here (post-build runs after
# overlay copy in target-finalize).
set -e
TARGET_DIR="$1"
NM_DIR="${TARGET_DIR}/etc/NetworkManager/system-connections"
if [ -d "${NM_DIR}" ]; then
    chmod 700 "${NM_DIR}"
    for f in "${NM_DIR}"/*.nmconnection; do
        [ -e "$f" ] || continue
        chmod 600 "$f"
    done
fi

# systemd 直接执行的 overlay 脚本补执行位（源码导入可能丢 file mode）
[ -f "${TARGET_DIR}/usr/lib/seed-ac3/apply-mirrors.sh" ] && chmod 755 "${TARGET_DIR}/usr/lib/seed-ac3/apply-mirrors.sh"
