#!/bin/sh
# SEED AC3: mount the USB recording disk (ext4, label FRIGATE_REC) onto
# Frigate's media directory so 24/7 recordings land on the HDD, not eMMC.
#
# Host path: Supervisor data is /mnt/data/supervisor; the Frigate add-on
# maps media:rw, so container /media/frigate == host
# /mnt/data/supervisor/media/frigate (recordings/clips/exports inside).
#
# Safety properties:
# - No disk: exit 0 immediately, never blocks boot.
# - Disk absent/failed: the underlying directory is made immutable
#   (chattr +i), so Frigate cannot silently fill the eMMC data
#   partition with recordings; writes fail visibly instead.
# - Mount failure is logged and non-fatal (exit 0).
# - Hot-plug after Frigate already started: the add-on container's bind
#   mount would not see the new host mount (rprivate), so best-effort
#   restart the Frigate add-on via the Supervisor API. At boot this
#   service runs before docker/supervisor, the socket is absent and
#   the restart step is skipped.
set -u

DEV=/dev/disk/by-label/FRIGATE_REC
TARGET=/mnt/data/supervisor/media/frigate
SOCK=/run/supervisor/supervisor/host/supervisor.sock
TAG=seed-ac3-frigate-rec

log() { logger -t "$TAG" "$*" 2>/dev/null || echo "$TAG: $*"; }

[ -b "$DEV" ] || exit 0
mountpoint -q "$TARGET" 2>/dev/null && exit 0

mkdir -p /mnt/data/supervisor/media "$TARGET" 2>/dev/null || exit 0
# Guard the eMMC: if the mount below fails or the disk is later removed,
# nothing can write recordings into the underlying directory.
chattr +i "$TARGET" 2>/dev/null || true

if ! mount -t ext4 -o noatime,commit=30 "$DEV" "$TARGET"; then
    log "mount $DEV on $TARGET failed; recordings will NOT fall back to eMMC"
    exit 0
fi
mkdir -p "$TARGET/recordings" "$TARGET/clips" "$TARGET/exports"
log "mounted $DEV on $TARGET"

# Hot-plug case: Supervisor already running -> restart Frigate add-on so
# its container picks up the mounted disk. Best effort only.
if [ -S "$SOCK" ] && command -v curl >/dev/null 2>&1 && command -v jq >/dev/null 2>&1; then
    slug=$(curl -s --max-time 10 --unix-socket "$SOCK" http://supervisor/addons 2>/dev/null \
        | jq -r '.data.addons[]? | select(.slug | test("frigate")) | select(.state == "started") | .slug' 2>/dev/null \
        | head -n1)
    if [ -n "${slug:-}" ]; then
        log "restarting Frigate add-on $slug to pick up recording disk"
        curl -s --max-time 60 --unix-socket "$SOCK" -X POST \
            "http://supervisor/addons/$slug/restart" >/dev/null 2>&1 || true
    fi
fi
exit 0
