// 首装加加载项仓库预设（dev4）：definst 流程经 Supervisor API
// （haversion.go 的 unix socket 通道）添加常用 add-on 仓库，
// 只加仓库、不自动装加载项。由 boot 标记 addon_repos 控制清单、
// definst 总开关控制是否执行；已存在跳过，装不上记状态不阻塞，
// 面板沿用 definst 重试/重置机制。
//
// 仓库清单（2026-12-23 核实 URL 存在且为有效 add-on 仓库）：
//   - community: Home Assistant Community Add-ons 官方社区仓库
//     （通常 Supervisor 已内置，存在即跳过；缺失时补上）
//   - zigbee2mqtt: Zigbee2MQTT 官方 add-on 仓库
//   - alexbelgium: alexbelgium 的第三方 add-on 集（国内常用，
//     维护活跃；第三方仓库，装加载项前自行判断）
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type addonRepo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

var addonRepoCatalog = map[string]addonRepo{
	"community": {
		ID: "community", Name: "Home Assistant Community Add-ons",
		URL:    "https://github.com/hassio-addons/repository",
		Source: "github.com/hassio-addons/repository（官方社区仓库，通常已内置）",
	},
	"zigbee2mqtt": {
		ID: "zigbee2mqtt", Name: "Zigbee2MQTT",
		URL:    "https://github.com/zigbee2mqtt/hassio-zigbee2mqtt",
		Source: "github.com/zigbee2mqtt/hassio-zigbee2mqtt（Zigbee2MQTT 官方）",
	},
	"alexbelgium": {
		ID: "alexbelgium", Name: "alexbelgium add-ons",
		URL:    "https://github.com/alexbelgium/hassio-addons",
		Source: "github.com/alexbelgium/hassio-addons（第三方，维护活跃）",
	},
}

var addonRepoOrder = []string{"community", "zigbee2mqtt", "alexbelgium"}

func normalizeRepoURL(u string) string {
	u = strings.TrimSpace(strings.ToLower(u))
	u = strings.TrimSuffix(u, "/")
	u = strings.TrimSuffix(u, ".git")
	return u
}

// addAddonRepos 等 Supervisor 就绪后逐个添加仓库。等待上限默认
// 5 分钟（首启 Supervisor 较慢），PANEL_REPO_WAIT_SEC 可覆盖（冒烟）。
func addAddonRepos(ids []string) map[string]definstItemResult {
	results := map[string]definstItemResult{}
	waitSec := 300
	if v, err := strconv.Atoi(os.Getenv("PANEL_REPO_WAIT_SEC")); err == nil && v >= 0 {
		waitSec = v
	}
	var existing []struct {
		Slug   string `json:"slug"`
		Name   string `json:"name"`
		Source string `json:"source"`
		URL    string `json:"url"`
	}
	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	for {
		data, err := supCall(http.MethodGet, "/store/repositories", nil, 30*time.Second)
		if err == nil {
			if json.Unmarshal(data, &existing) == nil {
				break
			}
			err = fmt.Errorf("解析仓库列表失败: %.200s", data)
		}
		if time.Now().After(deadline) {
			for _, id := range ids {
				results[id] = definstItemResult{Status: "failed",
					Detail: "Supervisor 未就绪，仓库未添加（可在面板重试）: " + err.Error()}
			}
			return results
		}
		if remain := time.Until(deadline); remain < 10*time.Second {
			time.Sleep(remain)
		} else {
			time.Sleep(10 * time.Second)
		}
	}
	have := map[string]bool{}
	for _, r := range existing {
		have[normalizeRepoURL(r.Source)] = true
		have[normalizeRepoURL(r.URL)] = true
	}
	for _, id := range ids {
		repo := addonRepoCatalog[id]
		if have[normalizeRepoURL(repo.URL)] {
			results[id] = definstItemResult{Status: "exists", Detail: "仓库已存在，跳过（" + repo.Source + "）"}
			continue
		}
		// Supervisor 会 git clone 仓库，国内网络可能较慢，给足超时
		_, err := supCall(http.MethodPost, "/store/repositories",
			map[string]any{"repository": repo.URL}, 5*time.Minute)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "already") {
				results[id] = definstItemResult{Status: "exists", Detail: "仓库已存在，跳过"}
			} else {
				results[id] = definstItemResult{Status: "failed",
					Detail: "添加仓库失败（多为网络问题，可在面板重试）: " + err.Error()}
			}
			continue
		}
		results[id] = definstItemResult{Status: "installed",
			Detail: "已添加加载项仓库 " + repo.URL + "（只加仓库，加载项在 HA 商店里按需装）"}
	}
	return results
}
