#!/bin/bash
# SEED AC3 image hook. U-Boot is in SPI NOR and not part of the image;
# only boot.scr + DTB + config files go to the hassos-boot FAT partition.
# TODO: confirm vendor U-Boot actually loads boot.scr from eMMC FAT
# (current bootcmd unknown until NOR env is dumped). If it boots a FIT
# image from the kernel partition instead, this hook/layout must change.

function haos_pre_image() {
    local BOOT_DATA="$(path_boot_dir)"

    cp "${BINARIES_DIR}/boot.scr" "${BOOT_DATA}/boot.scr"
    cp "${BINARIES_DIR}"/*.dtb "${BOOT_DATA}/"

    cp "${BOARD_DIR}/boot-env.txt" "${BOOT_DATA}/haos-config.txt"
    cp "${BOARD_DIR}/cmdline.txt" "${BOOT_DATA}/cmdline.txt"
    # Boot marker file (zone/mirrors/definst/lang). Named *.txt so the
    # HAOS rauc-hook backs it up/restores it across OTA updates.
    cp "${BOARD_DIR}/seed-ac3.txt" "${BOOT_DATA}/seed-ac3.txt"
}

function haos_post_image() {
    convert_disk_image_xz
}
