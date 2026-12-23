# 功能对齐清单：冬瓜HAOS 有 → SEED AC3 HAOS 现状

用户要求：「冬瓜haos有的 我们也要有」「8124 还可以升级备份回退 ha
版本，很自由，新版本有 bug 不兼容直接回滚」。

底稿：`wghaos-analysis/REPORT.md`（冬瓜 rpi3-64 18.3.1 解包分析，
§4/§5/§6/§8/§9 逐项对照）。边界不变：学做法自写，不复制其代码/
素材/品牌；不做云端 API 依赖、烘焙固定密钥、自建镜像仓库
（公开镜像源 + GitHub 替代）。

状态图例：✅ 已有（dev3 及以前）｜🟡 部分｜❌ 没有（已排期）｜
🚫 不做（写明替代）。「已有」均指代码已进镜像；**真机全未验证**
（刷机闸门：RAM 测试 + 读 U-Boot env + 备份 + 用户确认）。

## 1. 8124 伴侣面板（冬瓜 waxgourd-assistant）

| 冬瓜功能 | 我们现状 | 说明 |
|---|---|---|
| 8124 Web 管理面板（Go 单体） | ✅ 自写 panel8124（Go 静态单文件，仅标准库，中文响应式 UI） | dev1 起 |
| 系统状态（CPU/内存/温度/磁盘） | ✅ 概览页 | dev1 |
| 网络管理 | ✅ 网络与路由页（网口/流量/网关/DHCP 租约）+ 路由功能本身（冬瓜没有） | dev1 |
| 容器管理 | 🟡 HA 与容器页：容器列表、Supervisor 状态/重启、跳转 8123；无容器启停/删除/镜像管理 | 容器生命周期归 Supervisor 管，面板只看+重启；细粒度管理排 dev5（见 §10） |
| 日志查看 | ✅ 日志页（journalctl 按服务过滤，含新服务） | dev1，dev3 扩单位 |
| 镜像源切换 | ✅ 镜像源页（cn 预置/官方/自定义，立即应用或重启生效） | dev1 |
| OTA 升级 | ✅ 系统升级页（.raucb 上传校验+rauc install）+ dev3 在线检查/下载 | dev1/dev3 |
| **HA 版本升级/备份/回退** | ✅ **dev3 新增「HA 版本」页**（见 §2） | 用户点名需求 |
| 重启/关机 | ✅ 系统页（密码确认） | dev1 |
| 改密码/账号 | ✅ 首访设密（无烘焙口令，优于冬瓜固定 JWT 密钥）、登录限速、改密码 | dev1 |
| sqlite 状态库 | 🚫 不做：状态用 overlay 分区 JSON 文件（auth/mirrors/markers/definst/rollback/scan/bootcheck），单机够用、无迁移负担 | — |
| 云端 notice/snippet API | 🚫 不做：无云端依赖；公告类需求用 GitHub Release 说明替代 | 边界 |
| 蓝牙管理 hook | ❌ 没有：蓝牙走 HA 内置集成；面板不做蓝牙扫描/配对 | 排 dev5 评估 |
| webhookd/websocketd 管理通道 | 🚫 不做：面板自身 API 已覆盖；不额外开管理通道扩大暴露面 | — |
| 80 端口跟随转发到 HA | ❌ 没有：路由器 80 端口留给谁需用户定（面板/HA/不转发） | 排 dev4（需用户拍板） |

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
| 加载项版本管理 | ❌ | 归 Supervisor/HA 前端；面板不重复做。排 dev5 评估 |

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
| 构建元数据 os-release 扩展字段 | 🟡 VERSION_ID 含 devN；无 BUILD_DATE/GIT/ZONE 字段 | 排 dev4（构建脚本注入） |
| 面板改标记 | ✅ 标记与首装页（密码确认，重启生效） | dev2，dev3 加 autoscan |

## 4. 首启自动装（冬瓜 definst 预设集成）

| 冬瓜 CN 预设 | 我们 | 说明 |
|---|---|---|
| hacs | ✅ | dev2，官方 hacs.zip |
| xiaomi_miot / xiaomi_home | ✅ 米家 MIoT + 小米官方 | dev2 |
| midea_ac_lan / haier | ✅ 美的 / 海尔 | dev2 |
| bemfa（巴法云） | ❌ | 排 dev4 评估来源与维护状态后决定 |
| tuya_cloud_ha_bridge | ✅ 等价：涂鸦为 HA 内置集成，无需装 | dev2 注明 |
| ds_air / vivohomebridge | ❌ | 小众，排 dev5 按需 |
| wgi_supervisor_panel（自有面板集成） | 🚫 不做：8124 面板独立于 HA，不进 custom_components | — |
| addon/repo 自动装 | ❌ 只装集成，未自动加加载项仓库/装加载项 | 排 dev4（走 Supervisor API 加仓库） |
| 失败重试/开关 | ✅ 状态文件+面板重试/重置，只自动跑一次，不阻塞启动 | dev2 |

## 5. 镜像加速体系（冬瓜核心竞争力）

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| Docker Hub registry-mirrors | ✅ dockerproxy.net + daocloud + 1ms（实测可用，面板可切官方） | dev1 |
| GHCR 自建仓库 r.hassbus.com | 🚫 不自建：公共镜像 ghcr.nju.edu.cn + ghcr.dockerproxy.net（containerd hosts.toml） | 边界；单机不划算 |
| quay/gcr 镜像 | ✅ 南大 + daocloud | dev1 |
| pip 源 | ✅ 清华源（仅宿主） | dev1 |
| 开机测速选优 autoscan | ✅ dev3：标记 autoscan 控制，docker 启动前并发探测 /v2/、45s 超时、按延迟重排 cn 顺序；面板可手动测速/重排（密码确认）；只重排不擅自换方案 | 本机实测 9 个镜像站全可达并排序 |
| DNS 写死公共 DNS | 🟡 路由侧 dnsmasq 上游待真机定；未写死 223.6.6.6 等 | 排 dev4 随网络真机验证定 |
| DoH（doh-client/resolved） | ❌ | 排 dev5 评估（路由场景收益/复杂度） |
| 容器 OCI hooks 干预层 | 🚫 暂缓：收益不明、与 Supervisor 耦合深（REPORT §9 P3） | — |

## 6. 版本服务 + OTA 自动发现

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| version 服务 JSON（stable.json 结构） | ✅ 仓库 `scripts/make-version-json.py` 生成同结构 stable.json 随 Release 发布 | dev3 面板消费 |
| OTA 自动发现 | ✅ dev3：面板查 GitHub Release stable.json 直链（避 API 限流）→ API 兜底；显示当前/最新；一键下载 .raucb（大小校验+rauc info 验签）→ 既有安装流程 | 仓库尚无 Release 时明确报错（本机实测） |
| OTA 分发服务器 fw.* | 🚫 不自建：GitHub Releases 资产分发，github_proxy 可加速 | 边界 |
| RAUC A/B + 自签 | ✅ compatible=haos-seed-ac3，自签开发密钥（正式用前移走/重生成） | dev0 |
| Supervisor 无感切版本通道 | 🚫 不做：不劫持 Supervisor 版本服务，Core/Supervisor 走官方通道+镜像加速 | 避免与官方更新机制打架 |
| 自动编译矩阵（多 board×zone） | 🟡 仓库 CI 副本在 ci/workflows/（App 无 workflows 权限未推）；单 board 先行 | 排 dev4：用户手动启用 workflows 后验证 |

## 7. 配置持久化 bind-mount（冬瓜 68 个 .mount）

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| /etc 关键配置 bind 到 overlay/data | 🟡 部分：docker daemon.json + containerd certs.d 已 bind（镜像源）；面板状态在 overlay；HA 配置在 data（Supervisor 管） | dev1 |
| NetworkManager 配置持久化 | ❌ NM 连接在 rootfs 只读层，面板改网段/PPPoE 账号尚无持久化通道 | 排 dev4（路由配置面板化时一并做，逐项核对 HAOS bind 冲突） |
| passwd/shadow、/root、cron、exports 等 | ❌ | 排 dev5 按需扩围；root 密码/SSH 密钥持久化优先 |
| 代理配置 /etc/proxy | 🟡 github_proxy 标记覆盖下载场景；系统级代理未做 | 排 dev5 |

## 8. 开机编排与运维工具箱

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| ha-boot-check 开机自检 | ✅ dev3 seed-ac3-bootcheck：标记/镜像配置/br-lan/lan 口/DSA 模块/docker/Supervisor socket/磁盘/首装/面板密码逐项核对，落 bootcheck.json，面板系统页可实时重跑 | 本机冒烟过（异常项如实报） |
| 启动期编排顺序 | ✅ markers→autoscan→mirrors(bind)→containerd/docker→supervisor→panel/definst/bootcheck（systemd 依赖声明） | dev2/dev3 |
| ttyd 网页终端 7681 | ✅ dev3：镜像含 ttyd，**默认关**；面板开启生成随机口令（basic auth，cred 存 overlay 0600，口令只显示一次），root shell；可重置口令/关闭；勿映射公网 | 比冬瓜默认开更保守 |
| 运维工具预装 | 🟡 dev3 加 htop+nano（+既有 jq/curl/ethtool/conntrack 等）；git/vim/skopeo/compose/mc 未装（体积/构建成本） | 排 dev4 精选第二批（git+vim 优先） |
| 自有 CLI 群（wgcfg/wgver 等） | 🟡 面板子命令 gen-mirrors/boot-markers/firstboot-install/mirror-scan/boot-check；无独立 CLI 群 | 面板覆盖主要场景；排 dev5 |
| redis/nfs-server/crond/ntpd 预装 | 🚫 不预装：HA 加载项商店有对应服务，按需装；系统层只留必需 | 瘦镜像原则 |
| 蓝牙/无线配网工具 | ❌ AC3 无 WiFi（路由器定位）；蓝牙走 HA 集成 | — |

## 9. 硬件兼容扩展

| 冬瓜 | 我们 | 说明 |
|---|---|---|
| updates/ 第三方驱动包（USB WiFi 全家桶等） | ❌ 机制未做：内核模块随镜像交付（rtl837x_dsa/mtk_eth 靠 modalias 自加载，未真机验证） | 排 dev4：先真机验证现有驱动，再定外置模块目录+签名/版本绑定机制 |
| v4l2loopback/RF 驱动 | ❌ | 排 dev5 按需 |
| 多设备 board 矩阵 | 🟡 仓库结构预留多 board，当前只有 seed-ac3 | 有第二台设备再扩 |
| 路由功能（WAN/LAN/NAT/DHCP/PPPoE/DSA/PoE） | ✅ 我们有、冬瓜没有（核心差异） | dev0 起，真机未验证 |

## 10. 排期

- **dev4**：80 端口归属（需用户拍板）｜首装加加载项仓库（Supervisor
  API）+ bemfa 评估｜NM/路由配置持久化+面板改网段/PPPoE｜工具箱
  第二批 git/vim｜os-release 构建元数据｜CI workflows 启用验证｜
  外置驱动包机制（真机验证后）｜DNS 上游定版（随真机网络验证）。
- **dev5**：容器细粒度管理｜蓝牙面板管理评估｜DoH 评估｜
  bind-mount 扩围（/root、SSH 密钥、cron）｜独立 CLI｜小众集成
  按需（ds_air/vivohomebridge）｜加载项版本管理评估。
- **不做**：自建 GHCR/版本/OTA 服务器、云端 API、烘焙密钥、
  OCI hooks、工具箱堆料、劫持 Supervisor 版本通道。

## 11. dev3 交付小结

HA 版本管理全套（§2）+ 开机镜像测速选优 + OTA 自动发现
（GitHub Releases/stable.json）+ 开机自检 + ttyd（默认关带鉴权）
+ htop/nano + autoscan 标记。镜像 haos_seed-ac3-19.0.dev3.*，
dev0/1/2 保留。真机未验证项与刷机闸门不变。
