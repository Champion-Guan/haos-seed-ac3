# 构建与上游跟踪

## 增量层结构

本仓库不存整棵 HAOS 源码，只存增量层：

```
boards/beeconmini/seed-ac3/   board 配置、DTS、kernel fragment、驱动补丁、rootfs overlay
configs/seed_ac3_defconfig    Buildroot defconfig（引用上游 HAOS 的公共 fragment）
panel8124/                    自写管理面板源码（构建时编译进 overlay）
scripts/                      apply-overlay / build / 版本 JSON
upstream.lock                 锁定的官方版本（唯一真相源）
```

构建 = checkout 官方 `home-assistant/operating-system` 到 `upstream.lock`
版本 → `scripts/apply-overlay.sh` 叠加增量层 → 官方 Docker 构建
（`scripts/enter.sh make`）。增量层与上游的对应关系：
defconfig 引用的上游 fragment（kernel/v6.18.y/*.config 等）、
board 目录约定（meta/haos-hook.sh/boot-env.txt）均按官方 board 规范；
上游改名/删 fragment 时 apply-overlay 的一致性检查与构建会明确失败。

## 跟踪官方新版本

`check-upstream` workflow 每周查官方 release，有新版自动开 PR 改
`upstream.lock`；PR 触发试构建，绿了人工合并，冲突人工处理增量层。
合并后打 tag（`v<版本>`）触发矩阵构建并发布 Release——
刷机直接下最新版，不用先刷旧版再 OTA 升级。

## CI 资源现实

HAOS 全量构建约需 26G 磁盘、数小时 CPU。GitHub 免费 runner
（4 核/16G/约 14G 可用磁盘/6 小时上限）冷构建大概率超时或爆磁盘；
workflow 已做磁盘清理 + ccache/download cache，热构建可能过线但不保证。
推荐自托管 runner（小主机/NAS）：把 build.yml 的 `runs-on` 改为
`self-hosted` 即可。本地 Docker 构建不受此限。
