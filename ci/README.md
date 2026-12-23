# CI workflows

GitHub App 推送通道没有 workflows 权限，.github/workflows/ 无法由 Muse 直接推送。
本目录是两份 workflow 的副本。

状态（2026-12-23）：workflows 已由仓库所有者在网页启用
（.github/workflows/build.yml 已在远端，首跑失败为 panel build.sh
本地 Go 路径问题，已修复）。本目录副本与远端保持同步；
build.yml 的 push 触发 paths 已扩到 scripts/**、panel8124/**、
boards/**、configs/**、upstream.lock（远端如未扩，改脚本不会自动触发，
需网页编辑 .github/workflows/build.yml 或手动 Run workflow）。

后续更新 workflow：改本目录副本后，由仓库所有者在网页同步到
.github/workflows/，或本地 clone 移动后 git push（需 workflows 权限凭据）。
