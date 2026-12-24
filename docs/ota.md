# OTA 说明

- 升级包为 RAUC bundle（`.raucb`），A/B 分区切换，失败自动回退旧槽。
- Release 附 `stable.json`（仿官方结构自写）：board → version / image / ota，
  设备端面板据此发现新版本，也可手动在 8124 面板上传 .raucb 升级。
- 这是独立的自签名 OTA 通道，不使用官方 HAOS 或冬瓜HAOS 的升级服务。

## 签名密钥（长期密钥，OTA 连续性的关键）

官方 `rauc.sh` 只认构建容器 `/build`（源码树根）下的 `key.pem` /
`cert.pem`：找不到就现生成一把一次性自签钥匙。那样每版镜像的
keyring 只认自己那把钥匙，下一版 `.raucb` 验签过不了，只能全量重刷。

因此必须用同一把长期密钥签每一版：

- 私钥只存维护者 GitHub Secrets（`RAUC_KEY_B64` / `RAUC_CERT_B64`，
  base64 编码的 PEM）和维护者自己的备份，仓库内无私钥
  （.gitignore 覆盖 `*.pem`/`*.key`）。
- 公钥证书入库在 `docs/rauc-cert.pem`（.gitignore 例外），随镜像
  进入 rootfs 的 `/etc/rauc/keyring.pem`，设备只接受这把钥匙签的包。
- CI workflow 把 Secrets 解码到 runner 临时目录并设 `RAUC_KEY` /
  `RAUC_CERT` 环境变量；`scripts/build.sh` 进容器前把它们复制到
  源码树根 `key.pem` / `cert.pem`。未注入时 build.sh 明确警告并
  清掉残留钥匙，本版只能全量刷机，勿用于正式发布。
- 官方脚本不支持 intermediate 证书链，自签证书直接作 keyring。
- 换密钥 = keyring 变化 = 已刷设备无法 OTA 到新版，只能全量重刷，
  所以长期密钥一旦启用不要更换；私钥丢失同理。

### 维护者配置 Secrets（一次性）

在存有私钥文件的电脑上执行（不要把私钥内容发到聊天/工单）：

```sh
base64 -w0 key.pem    # 输出填入 GitHub Secrets: RAUC_KEY_B64
base64 -w0 cert.pem   # 输出填入 GitHub Secrets: RAUC_CERT_B64
```

macOS 的 base64 默认不换行，可直接 `base64 -i key.pem`。
填入位置：仓库 Settings → Secrets and variables → Actions →
New repository secret。填好后打 tag 触发的 CI 构建即用长期密钥签名，
产物日志应出现 `RAUC: 已注入长期签名密钥`，且不再出现自签警告。
