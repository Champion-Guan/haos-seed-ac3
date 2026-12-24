# 功能对齐清单：冬瓜HAOS 有 → SEED AC3 HAOS 现状

用户要求：「冬瓜haos有的 我们也要有」「8124 还可以升级备份回退 ha
版本，很自由，新版本有 bug 不兼容直接回滚」。

底稿：`wghaos-analysis/REPORT.md`（冬瓜 rpi3-64 18.3.1 解包分析，
§4/§5/§6/§8/§9 逐项对照）。边界不变：学做法自写，不复制其代码/
素材/品牌；不做云端 API 依赖、烘焙固定密钥、自建镜像仓库
（公开镜像源 + GitHub 替代）。

状态图例：✅ 已有（dev5 及以前）｜🟡 部分｜❌ 没有（已排期）｜
🚫 不做（写明替代）。「已有」均指代码已进镜像；**真机全未验证**
（刷机闸门：RAM 测试 + 读 U-Boot env + 备份 + 用户确认）。

## 1. 8124 伴侣面板（冬瓜 waxgourd-assistant）

| 冬瓜功能 | 我们现状 | 说明 |
|---|---|---|
| 8124 Web 管理面板（Go 单体） | ✅ 自写 panel8124（Go 静态单文件，仅标准库，中文响应式 UI） | dev1 起 |
| 系统状态（CPU/内存/温度/磁盘） | ✅ 概览页 | dev1 |
| 网络管理 | ✅ 网络与路由页（网口/流量/网关/DHCP 租约）+ 路由功能本身（冬瓜没有） | dev1 |
| 容器管理 | ✅ dev5：容器列表加启停/重启/日志/资源占用（docker CLI，写操作密码确认，Supervisor/HA 核心容器二次确认）；不做删除/镜像管理（归 Supervisor） | dev5 |
| 日志查看 | ✅ 日志页（journalctl 按服务过滤，含新服务） | dev1，dev3 扩单位 |
| 镜像源切换 | ✅ 镜像源页（cn 预置/官方/自定义，立即应用或重启生效） | dev1 |
| OTA 升级 | ✅ 系统升级页（.raucb 上传校验+rauc install）+ dev3 在线检查/下载 | dev1/dev3 |
| **HA 版本升级/备份/回退** | ✅ **dev3 新增「HA 版本」页**（见 §2） | 用户点名需求 |
| 重启/关机 | ✅ 系统页（密码确认） | dev1 |
| 改密码/账号 | ✅ 首访设密（无烘焙口令，优于冬瓜固定 JWT 密钥）、登录限速、改密码 | dev1 |
| sqlite 状态库 | 🚫 不做：状态用 overlay 分区 JSON 文件（auth/mirrors/markers/definst/rollback/scan/bootcheck），单机够用、无迁移负担 | — |
| 云端 notice/snippet API | 🚫 不做：无云端依赖；公告类需求用 GitHub Release 说明替代 | 边界 |
| 蓝牙管理 hook | 🟡 dev5 评估落地：AC3 无板载蓝牙（DTS 无蓝牙节点、wifi/PCIe disabled）；镜像含 bluez+btusb，面板「蓝牙·DoH·代理」页报适配器/服务/USB 状态并给 USB 适配器路径，配对走 HA 内置 bluetooth 集成，面板不做扫描/配对 | 硬件不支持如实标注 |
| webhookd/websocketd 管理通道 | 🚫 不做：面板自身 API 已覆盖；不额外开管理通道扩大暴露面 | — |
| 80 端口跟随转发到 HA | ✅ dev4：标记 `port80=off\|panel\|ha`，**出厂默认 off**（8124 独立）；panel 反代 8124、ha 反代 8123，面板可改、重启生效，绑定冲突只记日志 | 用户定默认关；真机未验证 |

## 2. HA 版本管理（dev3 核心交付，用户点名）

通道（已核实）：面板以 root 在宿主运行，经 Supervisor 宿主 unix
socket `/run/supervisor/supervisor/host/supervisor.sock` 以 HTTP 调
Supervisor API（宿主 `ha` CLI 同通道，socket 权限即鉴权，无 token）。

| 功能 | 状态 | 说明 |
|---|---|---|
| 显示 Core/Supervisor/HAOS 当前版本与可用更新 | ✅ | `/core/info`、`/supervisor/info`、`/os/info`（失败时 os-release 兜底并注明） |
| Core 升级到最新 | ✅ | 先自动备份（可关）→ `/core/update` → 核对实际版本 |
| Core 指定版本升/降级 | ✅ | 版本号格式校验；降级受 Supervisor/镜像可用性限制，拒绝时原样报错不静默 |
| Supervisor 更新 | ✅ | 最新或指定版本 |
| 操作前自动备份 full/partial 可选 | ✅ | full=完整；partial=仅 HA 配置；none=跳过（明确警告）；备份失败中止升级 |
| 备份列表/下载/删除/恢复 | ✅ | 恢复/删除需前端确认+密码；下载 tar 直传 |
| 一键回滚 | ✅ | 升级前记录旧版本+备份 slug（`ha-rollback.json`，先落盘再动手）；回滚=恢复备份→核对版本→必要时切回旧 Core；每步失败停步报错 |
| 写操作密码确认+前端确认 | ✅ | 与既有鉴权一致 |
| 长操作异步+进度 | ✅ | 单任务槽，后台 goroutine，面板 3 秒轮询阶段/日志，不阻塞 |
| HAOS 本体版本升降 | 🟡 | HAOS 走 raucb OTA（A/B 槽，失败自动回退旧槽）；面板可在线下载新版包，降级需手动上传旧版 .raucb |
| 加载项版本管理 | ✅ dev5：面板「加载项」页经 Supervisor API 看已装版本/可用更新/触发更新（密码+二次确认） | dev5 |

本机冒烟（mock Supervisor socket）：版本读取、错密拒绝、升级
latest+自动备份+回滚记录、一键回滚（恢复+切回）、备份列表/下载/
删除、降级到不存在版本明确报错——全过。真机未验证。

## 3. boot 标记驱动（冬瓜 zone/definst/nBoot.txt）

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| boot 分区小文件驱动行为 | ✅ `seed-ac3.txt`（.txt 跨 OTA 保留，FAT 刷机前可改） | dev2 |
| zone=cn/global | ✅ | dev2 |
| definst 默认安装清单 | ✅ definst + definst_items | dev2 |
| 镜像源默认 | ✅ mirrors=cn/official（面板手动设置优先） | dev2 |
| 语言 | ✅ lang | dev2 |
| GitHub 代理 | ✅ github_proxy（冬瓜无此项，我们为国内下载加的） | dev2 |
| 开机测速开关 | ✅ autoscan=on/off（dev3，出厂 on，缺失回退 off） | dev3 |
| 构建元数据 os-release 扩展字段 | ✅ dev4：板级 post-build 追加 `SEED_AC3_BUILD_DATE/GIT/ZONE`（ZONE 取 seed-ac3.txt 出厂 zone=cn；GIT 为 HAOS 树短 hash，脏树加 -dirty）；VERSION_ID 仍 `19.0.dev4`，扩展字段不影响 HAOS 版本解析 | 构建脚本注入 |
| 面板改标记 | ✅ 标记与首装页（密码确认，重启生效） | dev2，dev3 加 autoscan，dev4 加 port80/addon_repos/router_config |
| 80 端口 / 加载项仓库 / 路由配置来源标记 | ✅ `port80`（默认 off）、`addon_repos`、`router_config=panel\|factory`（改网段失联恢复通道） | dev4 |

## 4. 首启自动装（冬瓜 definst 预设集成）

| 冬瓜 CN 预设 | 我们 | 说明 |
|---|---|---|
| hacs | ✅ | dev2，官方 hacs.zip |
| xiaomi_miot / xiaomi_home | ✅ 米家 MIoT + 小米官方 | dev2 |
| midea_ac_lan / haier | ✅ 美的 / 海尔 | dev2 |
| bemfa（巴法云） | ✅ dev4 入首装清单：社区维护版 skddyj/bemfa（原 larry-wong 版停更且与新版 HA 不兼容；与官方 behome 方向相反，面板注明来源） | dev4 |
| tuya_cloud_ha_bridge | ✅ 等价：涂鸦为 HA 内置集成，无需装 | dev2 注明 |
| ds_air / vivohomebridge | ✅ dev5 入首装清单可选（2026-12-24 核实：mypal/ha-dsair master domain=ds_air；vivo/ha_vivohomebridge main domain=vivohomebridge）；小众/云依赖，不进出厂默认 definst_items，面板勾选后首装 | dev5 |
| wgi_supervisor_panel（自有面板集成） | 🚫 不做：8124 面板独立于 HA，不进 custom_components | — |
| addon/repo 自动装 | ✅ dev4：definst 经 Supervisor API 加加载项仓库（标记 `addon_repos=community,zigbee2mqtt,alexbelgium`，只加仓库不装加载项，已存在跳过、失败可面板重试） | dev4，真机未验证 |
| 失败重试/开关 | ✅ 状态文件+面板重试/重置，只自动跑一次，不阻塞启动 | dev2 |

## 5. 镜像加速体系（冬瓜核心竞争力）

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| Docker Hub registry-mirrors | ✅ dockerproxy.net + daocloud + 1ms（实测可用，面板可切官方） | dev1 |
| GHCR 自建仓库 r.hassbus.com | 🚫 不自建：公共镜像 ghcr.nju.edu.cn + ghcr.dockerproxy.net（containerd hosts.toml） | 边界；单机不划算 |
| quay/gcr 镜像 | ✅ 南大 + daocloud | dev1 |
| pip 源 | ✅ 清华源（仅宿主） | dev1 |
| 开机测速选优 autoscan | ✅ dev3：标记 autoscan 控制，docker 启动前并发探测 /v2/、45s 超时、按延迟重排 cn 顺序；面板可手动测速/重排（密码确认）；只重排不擅自换方案 | 本机实测 9 个镜像站全可达并排序 |
| DNS 写死公共 DNS | ✅ dev4 出厂定版 dnsmasq 上游 223.5.5.5 + 119.29.29.29，面板路由页可改（router.json 持久化） | 真机效果未验证 |
| DoH（doh-client/resolved） | ✅ dev5 自写：面板开关 DoH 上游（阿里 dns.alidns.com/腾讯 doh.pub，2026-12-24 本机核实可用），dnsmasq 上游指向本机转发器 127.0.0.1#5353（seed-ac3-doh），失败回退普通 DNS；**默认关**、可回退 | dev5，真机未验 |
| 容器 OCI hooks 干预层 | 🚫 暂缓：收益不明、与 Supervisor 耦合深（REPORT §9 P3） | — |

## 6. 版本服务 + OTA 自动发现

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| version 服务 JSON（stable.json 结构） | ✅ 仓库 `scripts/make-version-json.py` 生成同结构 stable.json 随 Release 发布 | dev3 面板消费 |
| OTA 自动发现 | ✅ dev3：面板查 GitHub Release stable.json 直链（避 API 限流）→ API 兜底；显示当前/最新；一键下载 .raucb（大小校验+rauc info 验签）→ 既有安装流程 | 仓库尚无 Release 时明确报错（本机实测） |
| OTA 分发服务器 fw.* | 🚫 不自建：GitHub Releases 资产分发，github_proxy 可加速 | 边界 |
| RAUC A/B + 自签 | ✅ compatible=haos-seed-ac3，自签开发密钥（正式用前移走/重生成） | dev0 |
| Supervisor 无感切版本通道 | 🚫 不做：不劫持 Supervisor 版本服务，Core/Supervisor 走官方通道+镜像加速 | 避免与官方更新机制打架 |
| 自动编译矩阵（多 board×zone） | 🟡 仓库 CI 副本在 ci/workflows/（App 无 workflows 权限未推）；单 board 先行 | 排 dev5：用户手动启用 workflows 后验证（dev4 未同步 GitHub） |

## 7. 配置持久化 bind-mount（冬瓜 68 个 .mount）

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| /etc 关键配置 bind 到 overlay/data | ✅ HAOS 自带 bind（核查确认）：NM system-connections、/etc/default、dropbear、hostname、hosts、modprobe.d、modules-load.d、sysctl.d、timesyncd.conf.d、udev/rules.d、usb_modeswitch.d、/root/.docker、/root/.ssh、/var/lib/{NetworkManager,bluetooth,systemd}、docker/journal（data）；localtime/vconsole.conf 为 overlay 软链。镜像源 docker/containerd 配置另有 bind（dev1） | dev1/HAOS |
| NetworkManager 配置持久化 | ✅ dev4：面板路由配置（网段/DHCP/PPPoE/DNS）存 overlay `router.json`（0600+上一份备份），开机 seed-ac3-router-config 在 NM 前把生成 keyfile 写进 HAOS 的 NM bind 源目录，dnsmasq/nft 生成配置 bind 覆盖只读层；与 HAOS bind 无冲突（不另加 NM bind）。附带修复：路由 sysctl 改放 /usr/lib/sysctl.d（原 /etc/sysctl.d 副本会被 HAOS 空 overlay bind 遮住），用户同名文件放 /etc/sysctl.d 可覆盖 | dev4，真机未验证 |
| /root 个人配置 | ✅ dev4 seed-ac3-persist：bind /root/.config、.vim、.gitconfig、.vimrc、.profile、.bash_history 到 overlay（占位文件随镜像、失败告警不阻塞）。SSH authorized_keys 本就由 HAOS /root/.ssh bind 持久化 | dev4 |
| 整个 /root bind | 🚫 不做：会遮住 HAOS 的 /root/.ssh 与 /root/.docker bind；改为逐项 bind（上行） | 冲突项 |
| passwd/shadow | 🚫 不 bind：OTA 后用户/口令漂移与锁死风险；root 登录靠 SSH 密钥（/root/.ssh 已持久化）+ 面板密码（overlay），dropbear 主机密钥 /etc/dropbear 已持久化 | 风险项，dev5 亦不排 |
| cron / exports | 🚫 不 bind：镜像无 crond/nfs-server（§8 瘦镜像原则），bind 空目录无意义；定时任务用 systemd timer/HA 自动化，文件共享装加载项 | 无守护进程 |
| 代理配置 /etc/proxy | 🟡 dev5 部分：面板配置 http_proxy 持久化（overlay proxy.json）+ 生成 profile.d bind，登录 shell 生效；**不劫持 Docker/Supervisor/容器**（改 daemon 代理需重启 Docker 且可能让 Supervisor 拉镜像走错路，风险大不做，容器内代理各加载项自配） | 风险评估后受限落地 |

## 8. 开机编排与运维工具箱

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| ha-boot-check 开机自检 | ✅ dev3 seed-ac3-bootcheck：标记/镜像配置/br-lan/lan 口/DSA 模块/docker/Supervisor socket/磁盘/首装/面板密码逐项核对，落 bootcheck.json，面板系统页可实时重跑 | 本机冒烟过（异常项如实报） |
| 启动期编排顺序 | ✅ markers→autoscan→mirrors(bind)→containerd/docker→supervisor→panel/definst/bootcheck（systemd 依赖声明） | dev2/dev3 |
| ttyd 网页终端 7681 | ✅ dev3：镜像含 ttyd，**默认关**；面板开启生成随机口令（basic auth，cred 存 overlay 0600，口令只显示一次），root shell；可重置口令/关闭；勿映射公网 | 比冬瓜默认开更保守 |
| 运维工具预装 | ✅ dev3 htop+nano，dev4 加 git（带 https 传输）+vim（含 runtime）；skopeo/compose/mc 仍未装（体积/收益） | dev4 |
| 自有 CLI 群（wgcfg/wgver 等） | ✅ dev5 独立 CLI `seed-ac3`（/usr/bin，面板二进制 cli 子命令同源逻辑）：status/network/containers/addons/mirrors/doh/proxy/bluetooth/ap/ota-check/logs | dev5 |
| redis/nfs-server/crond/ntpd 预装 | 🚫 不预装：HA 加载项商店有对应服务，按需装；系统层只留必需 | 瘦镜像原则 |
| 蓝牙/无线配网工具 | 🟡 dev5：蓝牙状态页（无板载，USB 路径）+ 自写配网中心（见下行） | — |
| BeeconMini 官方配网中心（AC/AP 配网） | 🟡 dev5+dev6 自写可达范围：LAN 设备/疑似 AP 发现（DHCP+ARP）、AP 登记/分组（模板按组关联）、WiFi 模板双频+主/访客/IoT 三 SSID（IoT 隐藏、配网窗口默认 15 分钟）保存/导出、终端列表/备注/在线状态、网络诊断（网关/互联网/DNS/地址冲突/HA 分级）、固件仓库登记（只登记不下发）、PoE/温度/风扇状态（待真机）、跳转 AP 管理页、CLI 同源（ap/terminals/diag/poe）。官方包已沙箱解包分析（beeconmini-analysis/REPORT.md）：下发走 CSDP 专有协议，**SSID/密码/射频自动下发、信道优化、漫游策略、AP 自动升级做不了**（不复制官方代码），面板明示 | 边界明示，dev6 已构建（真机未验） |

## 9. 硬件兼容扩展

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| updates/ 第三方驱动包（USB WiFi 全家桶等） | 🟡 dev4 机制骨架：`/mnt/overlay/seed-ac3-drivers/<kernel-release>/*.ko` 约定 + seed-ac3-drivers 开机按内核版本目录与 vermagic 双重匹配加载，版本不匹配拒绝并记录（load.log），无包零影响；不带任何驱动包、未真机验证、内核未开模块签名（仅 root 可写 overlay） | 待真机验证现有驱动后启用，排 dev5 |
| v4l2loopback/RF 驱动 | ❌ | 排 dev5 按需 |
| 多设备 board 矩阵 | 🟡 仓库结构预留多 board，当前只有 seed-ac3 | 有第二台设备再扩 |
| 路由功能（WAN/LAN/NAT/DHCP/PPPoE/DSA/PoE） | ✅ 我们有、冬瓜没有（核心差异） | dev0 起，真机未验证 |

## 10. 排期

- **dev4（已交付，2026-12-23）**：80 端口标记（默认 off）｜首装
  加载项仓库 + bemfa｜路由配置面板化+持久化（NM/dnsmasq/nft）｜
  工具箱 git/vim｜os-release 构建元数据｜bind 扩围（/root 个人
  配置，冲突/风险项注明不做）｜外置驱动包机制骨架｜DNS 上游
  出厂定版。CI workflows 启用未做（本轮未同步 GitHub），移 dev5。
- **dev5（已交付，2026-12-24）**：容器细粒度管理｜蓝牙状态页
  （无板载，USB 路径）｜DoH 开关（默认关）｜独立 CLI seed-ac3｜
  小众集成 ds_air/vivohomebridge 入清单可选｜加载项版本管理｜
  系统级代理受限落地（shell 层）｜自写配网中心（自动下发依赖
  官方协议做不了，官方包解包被风险检查拦截待放行）。未做：
  CI workflows 启用（App 无 workflows 权限，用户手动启用后
  验证）、外置驱动包真机验证（等真机）、v4l2loopback/RF 驱动
  （无需求/硬件未验）。
- **不做**：自建 GHCR/版本/OTA 服务器、云端 API、烘焙密钥、
  OCI hooks、工具箱堆料、劫持 Supervisor 版本通道、整个 /root
  与 passwd/shadow bind、cron/exports bind（无守护进程）。

## 11. dev4 交付小结

面板代码层（路由配置持久化、首装加载项仓库、bemfa、80 端口
标记默认 off）+ 构建层对齐：git/vim、bind 扩围
（seed-ac3-persist）、os-release 元数据
（SEED_AC3_BUILD_DATE/GIT/ZONE）、外置驱动包骨架
（seed-ac3-drivers，版本不匹配拒绝、无包零影响）、路由 sysctl
移 /usr/lib/sysctl.d 避 HAOS bind 遮挡。12 个 seed-ac3 服务
wants 齐。镜像 haos_seed-ac3-19.0.dev4.*（md5 见
finished-image/NATIVE-BUILD.md dev4 条目），dev0-3 保留。
真机未验证项与刷机闸门不变。

## 12. dev3 交付小结（历史）

HA 版本管理全套（§2）+ 开机镜像测速选优 + OTA 自动发现
（GitHub Releases/stable.json）+ 开机自检 + ttyd（默认关带鉴权）
+ htop/nano + autoscan 标记。镜像 haos_seed-ac3-19.0.dev3.*，
dev0/1/2 保留。真机未验证项与刷机闸门不变。

## 13. dev5 交付小结（收尾对齐，2026-12-24）

容器细粒度管理（启停/重启/日志/资源，密码+核心容器二次确认）｜
蓝牙状态页（无板载，USB 适配器路径）｜DoH 开关（阿里/腾讯源
核实可用，默认关，失败回退）｜独立 CLI seed-ac3｜加载项版本
管理（Supervisor API）｜系统级代理受限落地（shell 层，容器
不劫持并注明风险）｜ds_air/vivohomebridge 入首装清单可选
（核实仓库+domain，默认不装）｜自写配网中心（发现/登记/
WiFi 模板/导出；自动下发依赖官方专有协议做不了，官方包解包
被执行风险检查拦截，见 beeconmini-analysis/REPORT.md）。
本机冒烟（mock Docker/Supervisor/DoH）：容器错密拒绝/核心
二次确认/启停/日志/资源、加载项列表+更新、蓝牙状态、DoH
默认关→开启后 dnsmasq 上游切换+转发器收到查询并走 DoH POST
（UDP 回写被本机沙箱拦截，真机未验）、代理生成、配网中心
保存/导出/密码不回显、CLI 各命令——全过。镜像
haos_seed-ac3-19.0.dev5.*（md5 见 finished-image/NATIVE-BUILD.md
dev5 条目），dev0-4 保留。真机全未验证，刷机闸门不变。
剩余未做：CI workflows 启用（用户手动）、外置驱动包真机
验证、v4l2loopback/RF（无需求）、官方配网自动下发（协议
边界）、容器删除/镜像管理（归 Supervisor）。

## 14. dev6 配网中心可补项（已构建，真机未验）

依据官方包沙箱解包报告（CSDP 专有下发不做）：WiFi 模板扩
双频信道/功率/频宽 + 主/访客/IoT 三 SSID（加密/隐藏、IoT
配网窗口默认 15 分钟，密码 0600 落盘不回显、导出 JSON）｜
AP 分组 CRUD/改名跟随归组/删组回默认、分组模板关联｜终端
列表（DHCP+ARP、在线状态、备注持久化）｜网络诊断页
（网关/互联网/DNS/LAN/地址冲突/WiFi 说明/HA，分级展示）｜
固件仓库登记（型号/版本/文件/SHA256 校验，只登记不下发）｜
PoE/温度/风扇状态（thermal/hwmon/网口 carrier，PoE 每口
功率待真机）｜CLI ap/terminals/diag/poe 同源。
状态：2026-12-24 用户放行构建树后完成编译冒烟（vet+设密/
分组三 SSID/密码不回显/终端备注/固件 SHA 校验/诊断/CLI）、
dev6 增量重编 rc=0、解包核查（GPT 8 分区、boot 标记出厂值
不变、rootfs 面板 md5 6269340b… 与 panel8124-arm64 一致、
VERSION_ID=19.0.dev6、14 个 seed-ac3 服务、data.ext4 未重编）、
SHA256SUMS-dev6.txt/stable-dev6.json 生成，源码同步 GitHub。
产物 finished-image/out/haos_seed-ac3-19.0.dev6.img
1,002,459,136B md5 8ac47a3b57a1f96865aeecd9b3c0dd94；
.img.xz 322,462,376B md5 56821673a34818ce673f256a5a6b65dc；
.raucb 162,093,908B md5 92267f2d47b947550f347ca5672523a8
（rauc info 验签通过，compatible haos-seed-ac3，
Version 19.0.dev6）。dev0-5 保留。真机全未验证，刷机闸门不变。

## 15. 底座切官方正式版 18.5 → 18.5.beta1（已构建，真机未验）
用户 2026-12-24 决定：底座从官方开发分支（19.0.dev）切最新正式版 18.5，版本号跟官方走（用户定版 2026-12-24：正式版与官方完全一致不加后缀，
真机未验证的 beta 版加 beta 后缀，如 18.5.beta1，Release tag v18.5-beta1）。评估见 BASE-18.5-ASSESSMENT.md。
dev6 全部功能平移（面板/路由/镜像/标记/首装/配网中心），另首装加载项仓库新增
Scrypted（koush/scrypted）、Frigate（blakeblackshear/frigate-hass-addons）、
go2rtc（AlexxIT/hassio-addons），add-repo 方式、标记可关；摄像头说明按萤石 H.265+HKSV3、
Frigate 连续录像 USB 1TB 机械盘（ext4、独立供电、HA 数据不放机械盘、约 4-5 天覆盖）写。
与 19 底座差异：内核 6.18.58（vs .68）、Buildroot 2025.02.19、Docker 29.8.2/containerd 2.3.6、
ha CLI 容器版 + multicast 预载、erofs lz4hc12、DEPLOYMENT=production。
产物 finished-image/out/haos_seed-ac3-18.5.beta1.*，RAUC Version 18.5.beta1
（初版曾名 18.5.1，未发布，产物留底 .pre-mount 后缀）。
Frigate 录像盘挂载已烤进 rootfs：ext4 卷标 FRIGATE_REC 的 USB 盘经
seed-ac3-frigate-rec.service（开机 docker 前）+ udev 规则（热插）自动挂到
/mnt/data/supervisor/media/frigate（Frigate 容器 /media/frigate）；无盘不阻塞
启动，底层目录 immutable 防录像写进 eMMC，热插后经 Supervisor API 重启
Frigate 加载项拾取挂载。真机未验证，刷机闸门不变。

## 16. beta2 预载（2026-12-24）
HA Core + Scrypted/go2rtc/ESPHome/Mosquitto/Zigbee2MQTT/Samba/
Terminal&SSH/File editor 镜像预置进固件 data 分区，首启/首装
基本免下载（国内网络友好）；Frigate/Node-RED/Advanced SSH
因单文件 2GiB 上限未预置，首装走国内镜像源。img.xz 用
xz -9e，2,113,384,876B。真机未验证。
