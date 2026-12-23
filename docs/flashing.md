# 刷机说明（SEED AC3）

## 原理

启动件在 SPI NOR（BL2 / FIP / U-Boot 2023.07 / Factory / art），
本镜像不含 U-Boot，刷机只写 eMMC，NOR 不动。镜像为 GPT 八分区
（boot / kernel A/B / system A/B / bootstate / overlay / data），
厂商 U-Boot 从 boot FAT 分区加载 boot.scr 进入 HAOS。

## 刷前必做

1. **完整备份**原系统：NOR 各 MTD 分区、eMMC kernel/rootfs、系统配置，
   拷到电脑留存（Factory/art 含 MAC 与校准数据，只留自己电脑）。
2. **实测救砖路径**：按住 Reset 上电，确认能进 BeeconMini U-Boot
   网页恢复界面，并知道如何刷回原固件。进不去就不要刷。
3. **读 U-Boot env**：在原系统终端配置 fw_env.config 指向 NOR 的
   u-boot-env 分区，`fw_printenv` 导出并备份，确认 bootcmd 是从
   eMMC FAT 加载 boot.scr 还是固定读 kernel 分区；对不上时先备份
   原 bootcmd 再改 env（只改 env，U-Boot 本体不动），并写好回滚命令。
4. **RAM 测试**：先用 kexec 在内存里热启动测试内核，验证交换口、
   DSA 驱动、PoE，再写 eMMC。

## 刷入

从原系统终端把 `.img` 写入 eMMC（整盘写入会重建 GPT 分区表，
原系统分区随之消失，靠备份与恢复页回滚）：

```sh
xz -dc haos_seed-ac3-<版本>.img.xz | dd of=/dev/mmcblk0 bs=4M conv=fsync
sync && reboot
```

> 设备节点名以自己机器 `lsblk` 输出为准；写错盘即变砖，执行前再三确认。
> 运行中的系统写自身所在 eMMC 有风险，更稳妥的是从 RAM 测试系统或
> U-Boot 恢复环境写入。

## 首次开机

- LAN 口接电脑，DHCP 拿到地址后访问 `http://<网关>:8123`（HA），
  `http://<网关>:8124` 设置面板管理员密码。
- boot 分区 `seed-ac3.txt` 可改区域/镜像源/首启自动装清单，改完重启生效。
- WAN 口接光猫/上级路由，DHCP 或在面板里改 PPPoE 账号。

## 回滚

进 U-Boot 网页恢复刷回原固件，或用备份的分区镜像写回 eMMC 并恢复
原 bootcmd。NOR 未动，恢复路径始终存在（前提是刷前实测过恢复页）。
