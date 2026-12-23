#!/bin/sh
# ttyd 网页终端启动器：默认关，8124 面板开启时生成随机口令写入
# ttyd-cred（0600，user:pass）并建 ttyd-enabled 标记后启动本服务。
# root shell + basic auth，仅限局域网，勿映射公网。
set -e
STATE=/mnt/overlay/seed-ac3-panel
CRED=$(cat "$STATE/ttyd-cred")
exec /usr/bin/ttyd -p 7681 -W -c "$CRED" /bin/sh
