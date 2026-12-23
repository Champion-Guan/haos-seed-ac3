# SEED AC3 board notes

## boot-env.txt
`boot-env.txt` becomes `haos-config.txt` on the boot partition and is
imported by U-Boot (`env import -t`), so it must contain only real
`key=value` variables, no comments. It currently holds only
`console=tty0` (aligned with odroid-m1; AC3 has no display, harmless).

Vendor U-Boot environment lives in SPI NOR `u-boot-env @0x40000` (64K)
and has NOT been dumped yet (fw_printenv unconfigured on iStoreOS).
Do not write NOR env until the current bootcmd/bootargs are read out
and a recovery path is confirmed. HAOS A/B state goes to the eMMC
hassos-bootstate partition instead (see meta BOOT_ENV_SIZE).

## cmdline.txt
Only `earlycon`. `console=ttyS0,115200n8` is already hard-coded in
`uboot-boot.ush` bootargs_haos; do not duplicate it here.

## Fixes applied 2026-12-23 (offline, from HAOS-TODO-AUDIT.md)
- B4: board DTS synced from the corrected linux-tree copy
  (`&eth` now builds gmac0/gmac1/mdio; mainline mt7986a.dtsi has no
  `&gmac0`/`&gmac1`/`&mdio` labels). Verified: cpp+dtc compiles,
  only the pre-existing /memory unit-address warning.
- B1: kernel.config dropped 6 symbols that do not exist in mainline
  6.18 Kconfig (MTK_SOC_MT7986, MTK_WED, MTK_HNAT,
  NETFILTER_XT_TARGET_FLOWOFFLOAD, GPIO_MT7986, GPIO_EXPORT).
- B9: seed_ac3_defconfig dropped BR2_LINUX_KERNEL_USE_CUSTOM_CONFIG
  (no custom config file; arch defconfig + fragments, like
  generic-aarch64).
- B11: boot-env.txt / cmdline.txt as above.
- B14: no mksquashfs on the build VM; size estimate only — test
  Image 58.4MB compresses to 22.4MB gzip-9 / 16.0MB xz. Squashfs-lzo
  is weaker than gzip, so the default 24M kernel partition is
  borderline for an Image of this size; confirm with real mksquashfs
  at image assembly time (HAOS production Image size will differ).

Backups of pre-fix files: `*.bak-20261223` next to each file.
None of this is hardware-verified.
