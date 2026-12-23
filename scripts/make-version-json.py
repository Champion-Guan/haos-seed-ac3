#!/usr/bin/env python3
"""生成版本 JSON（仿官方 stable.json 结构，自写），供设备端 OTA 自动发现。
字段保持最小：board -> version / image / ota 文件名。发布到 GitHub Release 后
把 URL 换成 Release 资产直链即可。"""
import argparse, json

p = argparse.ArgumentParser()
p.add_argument("--version", required=True)
p.add_argument("--board", required=True)
p.add_argument("--out", required=True)
p.add_argument("--base-url", default="")
a = p.parse_args()

data = {
    a.board: {
        "version": a.version,
        "image": f"{a.base_url}haos_{a.board}-{a.version}.img.xz",
        "ota": f"{a.base_url}haos_{a.board}-{a.version}.raucb",
    }
}
with open(a.out, "w", encoding="utf-8") as f:
    json.dump(data, f, indent=2, ensure_ascii=False)
    f.write("\n")
print(f"wrote {a.out}")
