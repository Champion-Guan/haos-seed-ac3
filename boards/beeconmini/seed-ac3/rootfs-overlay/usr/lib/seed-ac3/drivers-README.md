# SEED AC3 外置驱动包（机制骨架，dev4，未真机验证）

把为**当前内核**编译的 `.ko` 放到：

```
/mnt/overlay/seed-ac3-drivers/<kernel-release>/
```

`<kernel-release>` 必须与 `uname -r` 完全一致（dev4 为
`6.18.68-haos`）。开机 `seed-ac3-drivers.service` 会：

1. 其他内核版本的目录一律拒绝加载并记录（journal + 本目录
   `load.log`）；
2. 每个 `.ko` 用 `modinfo` 核对 vermagic 首字段与运行内核一致，
   不一致拒绝；
3. 按 `order.txt`（可选，一行一个文件名）顺序、其余按文件名
   顺序 `insmod`；单个失败只记录，不阻塞启动。

没有驱动包时零影响（服务直接退出）。

注意：

- 内核未启用模块签名；能往 overlay 写文件即 root 权限，放进来的
  `.ko` 等于以 root 身份执行内核代码，只放自己编译/可信来源的。
- 固件文件（firmware）不在本机制内；需要固件的驱动仍要等镜像
  内置或后续扩展。
- OTA 升级换内核后，旧目录会被自动拒绝，需要为新内核重新编译
  放到新目录。
- 本机制**尚未真机验证**，镜像不带任何外置驱动包；真机验证
  现有 rtl837x_dsa/mtk_eth 后再决定正式启用方式。
