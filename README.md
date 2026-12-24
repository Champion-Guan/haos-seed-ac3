# HAOS for BeeconMini SEED AC3（非官方适配）

把完整 Home Assistant OS（HAOS，带 Supervisor / 加载项商店 / OTA）适配到
BeeconMini SEED AC3（MT7986A，2GB RAM，32GB eMMC，RTL8373 交换 + PoE），
并在同一系统里保留路由功能：WAN/LAN、NAT、DHCP、PPPoE、8 口 LAN 桥。

> 本项目是独立的社区适配，**不是** Home Assistant 官方项目，
> **也不是**冬瓜HAOS（wghaos），与两者均无隶属关系。系统底座是官方
> [home-assistant/operating-system](https://github.com/home-assistant/operating-system)，
> 本仓库只保存 AC3 的增量层（board 配置、设备树、驱动补丁、rootfs overlay、
> 自写 8124 管理面板、构建与 CI 脚本），构建时 checkout 官方指定版本再叠加。

## 分支策略

- `main`：正式版。版本号与官方 HAOS 完全一致（如 18.5），真机验证通过才合入。
- `beta`：测试版。版本号带 beta 后缀（如 18.5.beta1），新功能与官方升版跟踪先到这里，验证通过后合入 `main`。

## 特性

- 完整 HAOS：Supervisor、加载项、A/B 分区 + RAUC OTA（自签名）
- 路由一体：eth0=WAN（DHCP/PPPoE 双模板），RTL8373 8 个 LAN 口桥成 br-lan，
  dnsmasq DHCP + nftables NAT；PoE 由硬件自主供电
- 自写 8124 中文管理面板：系统/网络/容器状态、DHCP 租约、日志、
  镜像源切换、OTA 上传、重启；首次访问在局域网内设置管理员密码，无默认口令
- 国内镜像预置：Docker Hub / ghcr / quay / gcr / pip 镜像源，可在面板切换回官方源
- boot 分区标记文件（`seed-ac3.txt`）：改文件即可改区域、镜像源、首启自动装清单，免重编
- 首启自动装清单：HACS 与常用国内集成（米家/美的/海尔等），可开关、可重试
- HA 版本管理（8124「HA 版本」页）：Core/Supervisor 版本与更新、指定版本
  升/降级、升级前自动备份（完整/部分）、备份下载/恢复、一键回滚到升级前
- 开机镜像测速选优、OTA 在线检查（GitHub Releases + stable.json）、
  开机自检、ttyd 网页终端（默认关，面板开启生成随机口令）
- 与冬瓜HAOS 的逐项功能对齐清单见 [docs/FEATURE-PARITY.md](docs/FEATURE-PARITY.md)

## 支持机型

| 机型 | 状态 |
|---|---|
| BeeconMini SEED AC3 | 适配中（镜像已构建，**真机验证未完成**，见下方风险） |

仓库结构预留多 board（`boards/<vendor>/<board>/` + `configs/<board>_defconfig`），
CI 矩阵加一行即可扩展。

## 刷机与风险（务必先读）

- **保留厂商 U-Boot**：启动件（BL2/FIP/U-Boot/Factory/art）在 SPI NOR，
  本镜像不含 U-Boot，刷机只写 eMMC。BeeconMini 的 U-Boot 带网页恢复
  （按住 Reset 上电进恢复页），刷坏可重刷救回；但 AC3 恢复页入口请先在
  自己的机器上实测确认再刷。
- 刷机前：① 完整备份原系统（NOR 各分区 + eMMC kernel/rootfs + 配置）并拷离设备；
  ② 读出 U-Boot env 确认 bootcmd 的加载方式；③ 先做 RAM/kexec 测试验证
  内核与交换驱动，再写 eMMC。
- 当前未真机验证项：厂商 U-Boot 的 GPT/FAT boot.scr 引导链、RTL8373 DSA
  probe 与端口顺序、PoE 供电、驱动模块自动加载时序。刷机有变砖风险，
  后果自负；不确定就先别刷，等真机验证报告。
- 详细步骤见 [docs/flashing.md](docs/flashing.md)。

## 构建

本地构建（需 Docker，官方构建方式）：

```sh
./scripts/build.sh            # 按 upstream.lock 锁定的官方版本构建 seed-ac3
./scripts/build.sh seed-ac3   # 指定 board
```

脚本会：clone 官方 operating-system 到锁定版本 → 应用本仓库增量层 →
编译 8124 面板 → 调官方 Docker 构建 → 产物在 `out/`（.img.xz / .raucb / 校验文件）。

跟踪官方新版本：CI 每周检查官方 release，有新版自动开 PR 更新
`upstream.lock` 并试构建；rebase 冲突或构建失败时 CI 明确失败，
不会发布坏镜像。合并后打 tag 即触发矩阵构建并发布 Release，
刷机直接用最新版，无需先刷旧版再升级。见 [docs/building.md](docs/building.md)。

## OTA

Release 附带版本 JSON（仿官方 stable.json 结构），8124 面板据此在线发现并下载新版本；
升级包为 RAUC bundle，签名密钥只存在于维护者的 GitHub Secrets，
仓库内只有公钥说明。见 [docs/ota.md](docs/ota.md)。

## 许可证

- 本仓库自有代码（面板、脚本、配置、文档）：Apache-2.0，见 [LICENSE](LICENSE)
- 内核与 RTL837x DSA 驱动补丁：GPL-2.0（驱动源自社区 GPL 项目，见补丁头与
  [docs/licenses.md](docs/licenses.md)）
- HAOS / Buildroot 等上游组件按各自许可证（HAOS 为 Apache-2.0，
  Buildroot 与 Linux 内核为 GPL-2.0），构建产物分发时须遵守对应条款，
  尤其是 GPL 组件的源码提供义务——本仓库的补丁层即为对应源码的一部分。
