# 许可证清单

| 组件 | 许可证 | 说明 |
|---|---|---|
| 本仓库自有代码（panel8124、scripts、配置、文档） | Apache-2.0 | 见根目录 LICENSE |
| boards/*/patches/linux 的 RTL837x DSA 驱动补丁 | GPL-2.0 | 源自社区 GPL 项目 JiaY-shi/rtl837x-dsa-driver（源头 Ruijie GSW 驱动），补丁内保留原版权与许可头 |
| Linux 内核 | GPL-2.0 | 构建时从上游拉取 |
| Buildroot | GPL-2.0 | 上游 submodule |
| Home Assistant OS（operating-system） | Apache-2.0 | 构建时 checkout 官方仓库 |
| 设备树（DTS） | GPL-2.0 OR MIT（随内核约定） | 本仓库 DTS 为自写，兼容内核双许可 |

分发构建镜像时：GPL 组件（内核、驱动、Buildroot 产物）须提供对应源码——
本仓库的补丁层 + 上游官方仓库版本（upstream.lock）即构成对应源码来源，
Release 说明中应注明上游版本与本仓库 commit。

本仓库不含冬瓜HAOS（wghaos）的任何代码、二进制或素材；其分析结论仅以
自写实现形式借鉴做法（如 boot 标记、首启清单），不复制其专有内容。
