# 底座切官方正式版 18.5 — 评估（2026-12-24）

用户选定：底座从官方开发分支（19.0.dev, commit c91146d）切到最新
正式版 18.5（2026-11-06 发布，tag 18.5，commit fc301f5）。
版本号跟官方走：主版本与官方一致，修订加后缀递增，本版 18.5.1；
官方升 19.0 正式版后跟到 19.0.x。

## 差异对照（18.5 vs 现底座 19.0.dev c91146d）

| 项 | 18.5 正式版 | 19.0.dev（dev0-6） |
|---|---|---|
| Buildroot | 2025.02.19 | 2025.02.21 |
| 内核 | 6.18.58（官方 generic 钉版） | 6.18.68（我们钉版） |
| 内核 fragment | kernel/v6.18.y（同目录，内容小异） | 同 |
| Docker / containerd | 29.8.2 / 2.3.6 | 29.10.1 / 2.3.7 |
| ha CLI | 容器版（cli 插件预载） | 主机内置 |
| multicast | 预载（新装包含） | 新装移除 |
| rootfs 压缩 | 旧式 | zstd（镜像更小） |
| DEPLOYMENT | production | development |
| Supervisor 预载 | 构建时取 stable 通道最新（同） | 同 |
| data 分区脚本 | 旧接口（version.json/updater 只 channel） | 新接口（os-release.supervisor） |

## 平移可行性：可行，板级层与底座解耦

- DTS / RTL837x DSA 补丁：内核同 6.18 系列，补丁原样应用；
  defconfig 符号全保留（seed_ac3-config 实测：路由栈、ttyd/htop/
  nano/git/vim、hassio/docker 全在）。
- rootfs overlay / panel8124 / 路由 / 镜像 / 标记 / 首装 /
  配网中心 dev6：纯 overlay+面板二进制，与底座版本无关，原样平移。
- 面板 HA 版本管理走 Supervisor unix socket API，与 ha CLI
  容器版/主机版无关，不受影响。
- Supervisor 预载：构建时拉 stable 最新，版本与 19 底座一致；
  18.5 多预载 cli+multicast 两个容器（官方行为），data 分区略大。
- 唯一适配点：create-data-partition.sh 原生版按 18.5 旧接口改
  （supervisor 镜像名取 version.json，updater.json 只写 channel）。
- 版本号：meta VERSION_SUFFIX=1 → 18.5.1，os-release/产物名/
  RAUC Version/stable.json 一致。apply-overlay.sh 已加自动写
  suffix（取 upstream.lock 第三段），CI/本地构建同口径。
- 顺带修复仓库层两个隐患：驱动补丁分片 apply-overlay 未合并
  （CI 内核补丁会碎）、doh/proxy 服务 wants 链接缺失。

## 风险

- 全量重编（新工具链/包版本），免费 CI runner 超时/爆磁盘风险
  不变；本地原生构建兜底（用户已定）。
- Docker 29.8.2 较旧：Supervisor 当前版本兼容性由官方 18.5
  保证（正式版在售机型同底座），风险低。
- 内核 6.18.58 比 68 少 10 个 stable 小版本，无已知 AC3 相关
  影响；DSA 驱动真机 probe 仍未验证（与底座无关）。
- OTA 跨底座：dev6（19.0.dev6）与 18.5.1 之间 RAUC compatible
  同为 haos-seed-ac3，技术上可互刷，但版本号倒退，面板 OTA
  发现按 stable.json 走；正式发布以 18.5.x 为准，dev 系列封存。
- 真机未验证项不变：U-Boot 引导链、DSA probe/地址29/sds/口序、
  PoE、模块自加载、面板真机运行。刷机闸门不变。

## 结论（2026-12-24 构建完成）
可行且已完成：18.5.1 原生构建 rc=0，功能与 dev6 等价 + 首装仓库新增 Scrypted/Frigate/go2rtc。
适配点（构建中实际遇到）：① create-data-partition 18.5 接口重写 + supervisor 镜像名 {arch}→aarch64 替换；
② rauc.sh 硬编码 /build/key.pem|cert.pem（忽略 env），构建前软链我们的 dev 密钥到 /build；
③ erofs 官方 18.5 为 lz4hc12（19 的 zstd 在 18.5 host erofs-utils 不可用），defconfig 已对齐；
④ buildroot pkg-golang GOPROXY=direct 在本机网络挂死，本地改 proxy.golang.org（仅构建树）；
⑤ data 预载含 supervisor 2026.12.4/dns/audio/cli 2026.10.1/multicast/observer/landingpage。
产物：finished-image/out/haos_seed-ac3-18.5.1.{img,img.xz,raucb}，RAUC Version 18.5.1 compatible haos-seed-ac3。
真机未验证，刷机闸门不变。
