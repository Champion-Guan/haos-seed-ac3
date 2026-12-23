# SEED AC3 管理面板（8124）

自写实现，复刻冬瓜HAOS 8124 伴侣页的体验；不含其任何代码、素材或品牌，
不冒用其 OTA。单文件 Go（main.go + ui.go），仅标准库。

## 功能
- 概览：CPU/内存/温度/运行时长/磁盘/HA 可达性/系统版本
- 网络与路由：网口状态与流量、默认网关、DHCP 租约
- HA 与容器：Docker 版本、Supervisor 服务状态、容器列表、重启 Supervisor、跳转 8123
- 日志：journalctl 按服务过滤
- 镜像源：国内加速预置 / 官方源 / 自定义，保存下次重启生效或立即应用（重启 Docker）
- 系统升级：上传 .raucb 校验（rauc info）后安装（rauc install），重启切换
- 系统：重启/关机、修改管理员密码

## 鉴权（无烘焙默认口令）
- 首次访问（仅限局域网私有地址）设置管理员密码，至少 8 位；
  PBKDF2-SHA256 哈希存 `/mnt/overlay/seed-ac3-panel/auth.json`（0600）。
- 登录限速（5 次失败锁 5 分钟）；会话 cookie HttpOnly + SameSite=Strict，12 小时。
- 写操作（重启/关机/OTA/改镜像源/改密码）需再次输入密码确认。
- 忘记密码：在 HA 终端或 SSH 中删除 `auth.json` 并重启
  `seed-ac3-panel.service`，即可重新设密。
- 仅限局域网使用，勿把 8124 映射到公网（HTTP 明文）。

## 镜像源机制
- 配置存 `/mnt/overlay/seed-ac3-panel/mirrors.json`，默认国内加速预置。
- 面板生成 `generated/docker-daemon.json`（registry-mirrors，Docker Hub）
  与 `generated/certs.d/<registry>/hosts.toml`（ghcr/quay/gcr）。
- rootfs 只读：`seed-ac3-mirrors.service` 在 containerd/docker 启动前
  由 `apply-mirrors.sh` 把生成文件 bind-mount 到 `/etc/docker/daemon.json`
  与 `/etc/containerd/certs.d/...`；containerd 的 config.toml 已加
  registry config_path。真机未验证。
- pip 源预置在 `/etc/pip.conf`（仅宿主 python，容器不读）。

## 构建
```sh
./build.sh   # 用 HAOS 构建树的 host go 交叉编译 aarch64 静态二进制，
             # 并拷入板级 rootfs-overlay/usr/lib/seed-ac3/panel8124
```
之后跑 `finished-image/native-build.sh` 增量重编镜像。

## Boot 标记与首启自动装（dev2 起）
做法借鉴冬瓜HAOS 的 zone/definst 标记思路，格式与实现全部自写。
- 标记文件：boot 分区 `seed-ac3.txt`（FAT，刷机前电脑可改；
  .txt 命名使 HAOS rauc-hook 在 OTA 时备份/恢复、跨升级保留）。
  格式 key=value + `#` 注释：
  - `zone=cn|global`
  - `mirrors=cn|official`（面板手动改过镜像后以面板 mirrors.json 为准）
  - `definst=on|off` 首启自动装总开关
  - `definst_items=hacs,xiaomi_miot,xiaomi_home,midea_ac_lan,haier`
  - `lang=zh-CN|en` 面板语言
  - `github_proxy=` 可选 GitHub 下载代理前缀，空=直连
  出厂值 cn/cn/on/全清单/zh-CN。文件缺失/损坏/取值非法时逐项
  回退安全默认（global/official/off），不影响启动。
- `seed-ac3-markers.service` 开机解析标记，落
  `/mnt/overlay/seed-ac3-panel/markers-effective.json`；
  面板「标记与首装」页可查看/修改（密码确认，重启生效）。
- `seed-ac3-definst.service` 首启按清单自动装集成到
  `/mnt/data/supervisor/homeassistant/custom_components/`：
  HACS（github.com/hacs/integration 官方 hacs.zip）、
  米家 MIoT（al-one/hass-xiaomi-miot）、小米官方
  （Xiaomi/ha_xiaomi_home）、美的（georgezhao2010/midea_ac_lan）、
  海尔（banto6/haier）；涂鸦为 HA 内置集成无需装。
  zip 校验 manifest.json domain 后才落位；已存在的跳过。
  状态存 `definst-state.json`，只自动跑一次，失败不阻塞启动，
  面板可重试/重置。装好后仍需在 HA 设置里逐个添加配置。
- 子命令：`panel8124 boot-markers` / `firstboot-install [--force]`
  （另有原 `gen-mirrors`）。冒烟可用环境变量
  PANEL_BOOT_DIR/PANEL_STATE_DIR/PANEL_HA_CONFIG_DIR 指向临时目录。

## HA 版本管理（dev3 起）
面板「HA 版本」页：Core/Supervisor/HAOS 当前版本与可用更新、
Core 升级最新或指定版本升/降级、Supervisor 更新、升级前自动
备份（full/partial 可选）、备份列表/下载/删除/恢复、一键回滚
（恢复升级前备份 + 切回旧 Core）。写操作密码确认+前端确认，
长操作异步执行、页面轮询进度。
- 通道：面板以 root 在宿主运行，经 Supervisor 宿主 unix socket
  `/run/supervisor/supervisor/host/supervisor.sock` 以 HTTP 调
  Supervisor API（宿主 `ha` CLI 同通道，socket 权限即鉴权，
  无 token）。源码 haversion.go。
- 回滚记录存 `/mnt/overlay/seed-ac3-panel/ha-rollback.json`
  （旧版本+备份 slug，先落盘再升级）。
- 诚实边界：Core 降级受 Supervisor 与镜像仓库可用性限制，
  目标镜像拉不到或被拦截时明确报错，不静默。真机未验证
  （本机 mock Supervisor socket 冒烟通过）。

## dev3 其他对齐项（extras.go）
- 开机镜像测速选优：标记 `autoscan=on` 时 seed-ac3-autoscan
  在 docker 启动前并发探测预置镜像站（45s 超时）按延迟重排
  cn 顺序；面板镜像源页可手动测速/重排（应用需密码）。
- OTA 自动发现：系统升级页查 GitHub Releases 的 stable.json
  直链（避 API 限流，API 兜底），下载 .raucb 校验大小 +
  rauc info 后走既有安装流程。仓库可用 PANEL_OTA_REPO 覆盖。
- 开机自检：seed-ac3-bootcheck 逐项核对标记/镜像/网桥/驱动/
  服务/磁盘等，落 bootcheck.json；面板系统页可实时重跑。
- ttyd 网页终端（7681）：默认关。面板系统页开启时生成随机
  口令（basic auth，用户 panel，cred 存 overlay 0600，口令
  只显示一次），root shell；可重置口令/关闭。勿映射公网。
- 子命令新增：`mirror-scan` / `boot-check`。冒烟可用
  PANEL_SUPERVISOR_SOCK 指向 mock socket。
- 功能对齐全表见 project/FEATURE-PARITY.md（仓库 docs/ 同名）。

## dev4：路由配置 / 加载项仓库 / 80 端口（已构建进 dev4 镜像，真机未验证）
- 路由配置（「网络与路由」页，router.go）：LAN 网关 IP/掩码前缀、
  DHCP 范围与租期、WAN DHCP/PPPoE 二选一（账号密码）、DNS 上游
  （出厂定版 223.5.5.5 + 119.29.29.29）。严格校验（私有网段、
  DHCP 在网段内且不含网关、PPPoE 账号密码非空、DNS 合法），
  非法拒绝不落盘；写操作密码确认+前端确认，保存只落盘、重启生效。
  - 持久化：`/mnt/overlay/seed-ac3-panel/router.json`（0600，含
    PPPoE 密码，API 不回显密码），上一份备份 `router.json.prev`，
    面板可恢复上一份/出厂（192.168.50.1/24、DHCP .100-.200、WAN DHCP）。
  - 开机应用：`seed-ac3-router-config.service`（NM/dnsmasq/nft 之前）
    运行子命令 `apply-router-config`。HAOS 自带 bind 把
    `/mnt/overlay/etc/NetworkManager/system-connections` 挂到
    `/etc/NetworkManager/system-connections` 且只建空目录、不拷贝
    rootfs 板级 keyfile，故生成的 br-lan/lan1-8-slave/wan-dhcp/
    wan-pppoe keyfile 直接写进该 bind 源目录（0600，只覆盖托管
    连接）；dnsmasq 与 nftables 配置与镜像源同法 bind 覆盖只读层
    （`generated/router/seed-ac3-lan.conf`、`router.nft`），改网段/
    切 PPPoE（WAN_IF=ppp0）时 NM/DHCP/NAT 口径一致。bind 失败只
    告警不阻塞启动。
  - 防失联：保存前备份、前端明示新地址；失联时删 overlay 的
    `router.json` 后重启，或 boot 标记 `router_config=factory`
    后重启，均回出厂网段。router.json 损坏时自动回退上一份/出厂。
- 首装加载项仓库（addonrepos.go）：definst 流程经 Supervisor API
  `GET/POST /store/repositories` 添加仓库（只加仓库不装加载项），
  标记 `addon_repos=community,zigbee2mqtt,alexbelgium` 控制
  （definst 总开关下），已存在跳过、失败记 `definst-state.json`
  的 repos 字段并可面板重试，不阻塞启动。清单 2026-12-23 核实：
  hassio-addons/repository（官方社区，通常已内置）、
  zigbee2mqtt/hassio-zigbee2mqtt（官方）、alexbelgium/hassio-addons
  （第三方，维护活跃）。
- bemfa 集成加入 definst 清单：社区维护版 skddyj/bemfa（HA 实体
  同步到巴法云接语音助手；原 larry-wong 版已停更、与新版 HA 不
  兼容；与 bemfa 官方 behome 方向相反），来源在面板注明。
- 80 端口标记 `port80=off|panel|ha`（默认 off，8124 独立）：
  `seed-ac3-port80.service` 运行子命令 `port80-proxy`，panel 反代
  8124、ha 反代 8123，非法回退 off，面板标记页可改（密码确认、
  重启生效）；与占 80 的加载项/服务冲突时绑定失败并记日志，
  不影响 8124/8123。
- 新 API：`GET/POST /api/router`、`POST /api/router/rollback`；
  子命令新增 `apply-router-config`、`port80-proxy [panel|ha]`。
  冒烟可用 PANEL_NM_DIR/PANEL_ROUTER_BIND=0/PANEL_PORT80_ADDR/
  PANEL_REPO_WAIT_SEC 指向临时环境。真机未验证（NM keyfile 无
  uuid 沿用既有模板、bind 与服务时序、PPPoE 拨号、Supervisor
  仓库添加均待真机）。
