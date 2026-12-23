# CI workflows

GitHub App 推送通道没有 workflows 权限，.github/workflows/ 无法由 Muse 直接推送。
本目录是两份 workflow 的副本。启用方法（二选一）：
1. 在 GitHub 网页上新建 .github/workflows/build.yml 与 check-upstream.yml，内容粘贴本目录对应文件；
2. 本地 clone 后把 ci/workflows/*.yml 移到 .github/workflows/ 再 git push（需 workflows 权限的凭据）。
