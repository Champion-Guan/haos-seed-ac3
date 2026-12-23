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
