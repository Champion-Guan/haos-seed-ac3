# OTA 说明

- 升级包为 RAUC bundle（`.raucb`），A/B 分区切换，失败自动回退旧槽。
- Release 附 `stable.json`（仿官方结构自写）：board → version / image / ota，
  设备端面板据此发现新版本，也可手动在 8124 面板上传 .raucb 升级。
- 签名：RAUC 私钥只存维护者 GitHub Secrets（`RAUC_KEY_B64` /
  `RAUC_CERT_B64`，base64 编码的 PEM），仓库内无私钥；本地自构建
  请生成自己的开发证书，设备只接受与 rootfs 内 keyring 对应的签名，
  换密钥需重编镜像。公钥随镜像分发，私钥永不入库（.gitignore 已覆盖）。
- 这是独立的自签名 OTA 通道，不使用官方 HAOS 或冬瓜HAOS 的升级服务。
