# BeeconMini 官方「配网中心」包分析报告

- 对象：用户提供的 `beeconmini2-seed-ac3_1.7.1.run`（1.78MB，
  Makeself 自解压），用户两次明确同意沙箱解包只读分析
  （2026-12-24 01:02、01:03 CST）。
- 方法：沙箱内解析 Makeself payload → 内含
  `beeconmini2-seed-ac3-1.7.1.apk`（OpenWrt apk v3 / ADB 格式，
  raw deflate）；自写 ADB 解析器（按公开 apk-v3 规格）提取
  元数据、文件清单（264 文件）与文件内容，只读查看文本
  （脚本/Lua/JS/配置/界面文案）。**未运行任何官方二进制，
  未复制官方代码/二进制/素材进我们镜像。**

## 包的真实构成：不只是配网中心，是 BeeconMini 2.0 整套

- 包名 `beeconmini2-seed-ac3` 1.7.1，描述「BeeconMini 2.0
  for SEED AC3」，aarch64_cortex-a53，依赖 libc/liblua/
  libubox/libubus/uci/luci-lib-jsonc；install.sh 要求官方
  `bm-gsw` 交换组件在场，安装前卸载旧 `app-meta-beeconmini`
  与 `bxplug`（新版替代旧 AC 管理）。
- 核心守护：`bxplug`（560KB ELF，AC 控制器，LuCI 经
  `/tmp/bxplug.sock` unix socket 与之通信）、`cldcli`
  （174KB，云客户端，`minicloud_enabled` 默认关）、
  `rtlgsw`（271KB，交换芯片管理，`/tmp/rtlgsw.sock`）、
  `aesc`/`ceinfo`/`strmac` 等小工具。
- 界面：LuCI 控制器 `beeconmini2.lua` + Vue/Element-Plus
  前端（www/luci-static/resources/beeconmini2/，约 150 文件）；
  另有 HA/OpenClaw 镜像管理（bm_ha/bm_oc、上传 cgi、
  openclaw.json——内含弱默认口令配置，安全上勿照搬）。
- 检测子系统：`usr/lib/lua/bmnetcfg/` 一组 detect 模块
  （wan/lan/wifi/sta/ping/cfg/link/runtime 等，约 500KB），
  做互联网/光猫/局域网/WiFi/终端会话/地址冲突等诊断。
- 配置与状态：UCI `bmnetcfg`（旁路模式、minicloud、IPv6、
  WAN 速率）、`apinfos`、`rtmgr`、`rtlgsw`、`pseinfo`
  （PoE）、`faninfo`；JSON 状态 `/etc/json/{apinfos,baseinfo,
  devinfo,groups,rpolicys,stanote}`；运行参数
  `rtmgr.run.args`（mesh 开、漫游阈值、信道、AC 探测、
  LAN VLAN 6 等）。

## 配网中心功能（界面文案 + 配置模型实测）

- **AP 自组网/发现**：在线自组网、AP 列表（暂无 AP 设备/
  当前无 AP 配置）、AP 分组（默认分组/新建分组、group_cfgdef）、
  AP 固件仓库与升级（上传 bin 固件、同步固件、在线升级、
  升级校验/进度）。
- **WiFi 配置下发模型**（csdp/cfgdef 默认模板）：双频
  wifi-device（2.4G 信道/功率/频宽 20、5G 频宽 160）+
  主 SSID（BM_WIFI / BM_WIFI_24G）、访客 SSID、IoT 隐藏
  SSID（BMoT，配网模式开启 15 分钟自动关闭）；加密类型、
  隐藏、功率、频宽均可配。
- **射频/漫游优化**：射频优化（对每台 AP 双频信道/功率
  优化、优化记录）、漫游优化/漫游灵敏度/触发阈值、
  低速终端剔除阈值、手动剔除终端 MAC、终端策略
  （rpolicys 默认策略：多组阈值参数）。
- **网络管理**：WAN/LAN 设置、旁路模式（关 DHCP 并禁用
  部分配网功能）、端口映射、流控、USB WAN/供电、用户列表、
  温度历史、PoE 功率、风扇。
- **云端**：`cloud.beeconx.com.cn`（产品规格、按型号/版本
  升级查询、广告横幅），小程序远程管理文案；云客户端
  默认关闭（minicloud_enabled=0），本地配网不依赖云。

## 协议判断

- AC↔AP 发现与配置下发在 `bxplug` 二进制内，脚本层以
  `csdp` 命名其回调（cfgset/cfgdef/groups_save/apinfos_save/
  cloud_fwdl/csdp_fwdl 固件下发、chan_optimize 信道优化、
  speed_set 等，bxplug 以参数调用这些 shell 脚本落盘）。
  无 CAPWAP/TR-069/CWMP 字样，判断为**厂商专有协议
  （CSDP）**，无公开文档；具体端口/报文在二进制内，
  本次只读文本分析未逆向二进制，不臆测端口号。
- 界面↔守护是本地 unix socket + JSON action，属本地 IPC，
  与 AP 下发协议无关。

## 对 dev5 自写配网中心的可补项与可行性

已自写（dev5）：LAN/AP 发现（DHCP+ARP）、AP 登记、
WiFi 模板保存/导出、跳转 AP 管理页、CLI。

可自写补强（不依赖专有协议，建议下一版）：
1. WiFi 模板按官方模型扩：主/访客/IoT 三 SSID、双频
   信道/功率/频宽、加密/隐藏、配网模式 15 分钟计时提醒；
2. AP 分组管理（分组 CRUD、AP 归组、按组导出模板）；
3. 终端列表与策略页：在线终端（DHCP/ARP/流量）、备注
   （stanote 等价）、手动剔除仅能做 DHCP/防火墙层面的
   封禁并明示非无线踢除；
4. 网络诊断页：WAN/LAN/WiFi/地址冲突/网关检测的自写版
   （ping/ARP/路由探测），对齐 detect 子系统的可见功能；
5. 固件仓库：AP 固件文件登记/校验和/版本记录（仅存储
   管理，不自动下发）；
6. PoE/风扇/温度状态页（依赖真机驱动验证后）。

做不了（明确不可行，除非逆向专有协议或官方开放接口）：
- SSID/密码/射频参数**自动下发**到官方 AP、信道自动
  优化执行、漫游策略下发、低速终端无线剔除、AP 固件
  自动升级下发——均走 CSDP 专有协议，bxplug 闭源。
  替代路径：导出模板手工填 AP 管理页；或用户保留官方
  iStoreOS 环境用官方配网中心（与单系统 HAOS 目标冲突，
  仅作说明）；或后续抓包逆向（工作量大、协议可能加密，
  不承诺）。
