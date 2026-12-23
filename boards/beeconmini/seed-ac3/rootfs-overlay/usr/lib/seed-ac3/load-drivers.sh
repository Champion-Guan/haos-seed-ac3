#!/bin/sh
# SEED AC3 dev4: external driver package mechanism (skeleton only).
#
# Convention (see drivers-README.md next to this script):
#   /mnt/overlay/seed-ac3-drivers/<kernel-release>/*.ko
#   /mnt/overlay/seed-ac3-drivers/<kernel-release>/order.txt (optional,
#     one .ko filename per line, load order; unlisted .ko load after,
#     alphabetically)
# <kernel-release> must equal `uname -r` exactly. Packages for other
# kernel releases are refused and logged, never loaded. Each .ko is
# additionally checked with modinfo: vermagic's first field must equal
# `uname -r`, otherwise it is refused. Load failures are logged and
# boot continues; with no driver package this is a no-op.
#
# NOT verified on hardware and no driver package is shipped: this is
# the mechanism only, to be enabled for real use after on-device
# validation (FEATURE-PARITY.md section 9). Kernel module signing is
# not enabled in this kernel, so only root-writable overlay content is
# loaded and placing a .ko here is equivalent to root kernel code.

BASE=/mnt/overlay/seed-ac3-drivers
KREL=$(uname -r)
LOG="$BASE/load.log"

log() { echo "seed-ac3 drivers: $*"; }

mkdir -p "$BASE" 2>/dev/null || { log "cannot create $BASE, skipping"; exit 0; }
# Keep the convention discoverable on-device.
if [ ! -f "$BASE/README.md" ] && [ -f /usr/lib/seed-ac3/drivers-README.md ]; then
    cp /usr/lib/seed-ac3/drivers-README.md "$BASE/README.md" 2>/dev/null
fi

# Refuse (and record) packages built for other kernels.
for d in "$BASE"/*/; do
    [ -d "$d" ] || continue
    name=$(basename "$d")
    if [ "$name" != "$KREL" ]; then
        log "refusing driver package for kernel '$name' (running '$KREL'): $d"
    fi
done

DIR="$BASE/$KREL"
if [ ! -d "$DIR" ]; then
    log "no driver package for kernel $KREL (no-op)"
    exit 0
fi

# Build the load list: order.txt first, then remaining *.ko sorted.
LIST=""
if [ -f "$DIR/order.txt" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in ''|'#'*) continue ;; esac
        LIST="$LIST $line"
    done < "$DIR/order.txt"
fi
for f in "$DIR"/*.ko; do
    [ -e "$f" ] || continue
    base=$(basename "$f")
    case " $LIST " in *" $base "*) ;; *) LIST="$LIST $base" ;; esac
done

if [ -z "$LIST" ]; then
    log "driver dir $DIR is empty (no-op)"
    exit 0
fi

{
    echo "=== $(date -Is 2>/dev/null || date) kernel $KREL ==="
    for base in $LIST; do
        f="$DIR/$base"
        if [ ! -f "$f" ]; then
            echo "MISSING $base (listed in order.txt, not present)"
            continue
        fi
        vermagic=$(modinfo -F vermagic "$f" 2>/dev/null | awk '{print $1}')
        if [ "$vermagic" != "$KREL" ]; then
            echo "REFUSED $base: vermagic '${vermagic:-unknown}' != running kernel '$KREL'"
            continue
        fi
        if insmod "$f" 2>/tmp/seed-ac3-insmod.err; then
            echo "LOADED $base"
        else
            echo "FAILED $base: $(cat /tmp/seed-ac3-insmod.err 2>/dev/null)"
        fi
    done
} >> "$LOG" 2>/dev/null

log "driver package for $KREL processed, see $LOG"
exit 0
