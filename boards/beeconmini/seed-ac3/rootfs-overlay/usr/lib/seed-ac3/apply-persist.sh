#!/bin/sh
# SEED AC3 dev4: extra bind-mount persistence for root's own config.
#
# HAOS already bind-mounts (haos-bind.target, verified in tree):
#   /etc/NetworkManager/system-connections, /etc/default, /etc/dropbear,
#   /etc/hostname, /etc/hosts, /etc/modprobe.d, /etc/modules-load.d,
#   /etc/sysctl.d, /etc/systemd/timesyncd.conf.d, /etc/udev/rules.d,
#   /etc/usb_modeswitch.d, /root/.docker, /root/.ssh (authorized_keys),
#   /var/lib/{NetworkManager,bluetooth,systemd}, /var/lib/docker (data),
#   /var/log/journal (data); /etc/localtime and /etc/vconsole.conf are
#   symlinks into overlay. Panel/router state already lives on overlay
#   (router.json, mirrors generated config bind, dnsmasq/nft bind).
#
# This script only adds what HAOS does not cover and is safe to bind:
#   /root/.config, /root/.vim (dirs), /root/.gitconfig, /root/.vimrc,
#   /root/.profile, /root/.bash_history (files, placeholders shipped in
#   rootfs so the bind target exists on the read-only rootfs).
# Deliberately NOT bound (see FEATURE-PARITY.md section 7):
#   whole /root (would hide HAOS /root/.ssh + /root/.docker binds),
#   /etc/passwd|shadow (OTA/user drift, lockout risk; SSH keys already
#   persist via /root/.ssh, dropbear host keys via /etc/dropbear),
#   cron spool / /etc/exports (no crond/nfs-server in image by design).
#
# Failure policy mirrors apply-mirrors.sh intent but never blocks boot:
# each bind is best-effort, failures are logged and boot continues.
# Re-running is safe: already-bound targets are skipped.

SRC=/mnt/overlay/root
warn() { echo "seed-ac3 persist: WARNING: $*" >&2; }

already_bound() {
    # $1 = target path; true if it is a mount point already
    grep -q " $1 " /proc/mounts 2>/dev/null
}

bind_dir() {
    name=$1
    mkdir -p "$SRC/$name" 2>/dev/null || { warn "cannot create $SRC/$name"; return; }
    chmod 700 "$SRC/$name" 2>/dev/null
    if already_bound "/root/$name"; then return; fi
    mount --bind "$SRC/$name" "/root/$name" 2>/dev/null \
        || warn "bind $SRC/$name -> /root/$name failed (continuing)"
}

bind_file() {
    name=$1 mode=$2
    if [ ! -f "$SRC/$name" ]; then
        # Seed from the shipped placeholder (empty) on first boot.
        cp -p "/root/$name" "$SRC/$name" 2>/dev/null \
            || : > "$SRC/$name" 2>/dev/null \
            || { warn "cannot seed $SRC/$name"; return; }
    fi
    chmod "$mode" "$SRC/$name" 2>/dev/null
    if already_bound "/root/$name"; then return; fi
    mount --bind "$SRC/$name" "/root/$name" 2>/dev/null \
        || warn "bind $SRC/$name -> /root/$name failed (continuing)"
}

mkdir -p "$SRC" 2>/dev/null || { warn "cannot create $SRC"; exit 0; }
chmod 700 "$SRC" 2>/dev/null

bind_dir .config
bind_dir .vim
bind_file .gitconfig 600
bind_file .vimrc 644
bind_file .profile 644
bind_file .bash_history 600

echo "seed-ac3 persist applied"
exit 0
