// 首启自动装清单：按 boot 标记 definst/definst_items，在首启时把
// HACS 与国内常用集成装进 HA 配置目录 custom_components/。
// 做法借鉴冬瓜HAOS 的 definst 预设思路，清单与实现全部自写；
// 所有包均来自公开 GitHub 仓库，来源写死在下表，不装来路不明的包。
//
// 机制：seed-ac3-definst.service 开机后运行 firstboot-install；
// 状态存 overlay 的 definst-state.json，只自动跑一次（done 后跳过），
// 失败项保留状态，面板可查看并重试。装不上只记状态，不阻塞启动/HA。
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type definstItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Domain string `json:"domain"`
	Source string `json:"source"` // 公开来源说明，面板展示
	URL    string `json:"-"`      // 下载地址（zip）
	// zip 内 custom_components/<domain> 的相对位置：
	// "root" = zip 根即组件文件（HACS hacs.zip）；"repo" = 仓库归档，
	// 组件在 <repo>-<branch>/custom_components/<domain>/
	Layout string `json:"-"`
}

// 清单（2026-12-23 核实：仓库与 manifest.json domain 均存在）：
//   - hacs: HACS 官方发布包
//   - xiaomi_miot: al-one 米家 MIoT
//   - xiaomi_home: 小米官方 Xiaomi Home
//   - midea_ac_lan: 美的空调局域网
//   - haier: banto6 海尔智家
//   - bemfa: 巴法云（HA 实体同步到巴法云接小爱/天猫精灵/小度语音）。
//     原 larry-wong/bemfa 已停更且与新版 HA 不兼容；现用社区维护版
//     skddyj/bemfa（2026-12-23 核实：main 分支 manifest domain=bemfa、
//     paho-mqtt 2.1.0 已适配新版 HA）。注意与 bemfa 官方 behome 集成
//     方向相反（behome 是把巴法云设备接入 HA），冬瓜预设的 bemfa 是
//     语音同步方向，故选 skddyj 版并在面板注明来源。
//
// 涂鸦为 HA 内置集成（tuya），无需安装，不在清单内。
var definstCatalog = map[string]definstItem{
	"hacs": {
		ID: "hacs", Name: "HACS（社区商店）", Domain: "hacs", Layout: "root",
		Source: "github.com/hacs/integration 官方发布包 hacs.zip",
		URL:    "https://github.com/hacs/integration/releases/latest/download/hacs.zip",
	},
	"xiaomi_miot": {
		ID: "xiaomi_miot", Name: "米家 MIoT (al-one)", Domain: "xiaomi_miot", Layout: "repo",
		Source: "github.com/al-one/hass-xiaomi-miot",
		URL:    "https://codeload.github.com/al-one/hass-xiaomi-miot/zip/refs/heads/master",
	},
	"xiaomi_home": {
		ID: "xiaomi_home", Name: "小米官方 Xiaomi Home", Domain: "xiaomi_home", Layout: "repo",
		Source: "github.com/Xiaomi/ha_xiaomi_home",
		URL:    "https://codeload.github.com/Xiaomi/ha_xiaomi_home/zip/refs/heads/main",
	},
	"midea_ac_lan": {
		ID: "midea_ac_lan", Name: "美的空调局域网", Domain: "midea_ac_lan", Layout: "repo",
		Source: "github.com/georgezhao2010/midea_ac_lan",
		URL:    "https://codeload.github.com/georgezhao2010/midea_ac_lan/zip/refs/heads/master",
	},
	"haier": {
		ID: "haier", Name: "海尔智家", Domain: "haier", Layout: "repo",
		Source: "github.com/banto6/haier",
		URL:    "https://codeload.github.com/banto6/haier/zip/refs/heads/master",
	},
	"bemfa": {
		ID: "bemfa", Name: "巴法云 bemfa（语音同步，社区版）", Domain: "bemfa", Layout: "repo",
		Source: "github.com/skddyj/bemfa（社区维护版；原 larry-wong 版已停更）",
		URL:    "https://codeload.github.com/skddyj/bemfa/zip/refs/heads/main",
	},
	// dev5 小众集成（2026-12-24 核实仓库+manifest domain）：
	// ds_air: mypal/ha-dsair master 分支 domain=ds_air v2.1.1（大金空调）；
	// vivohomebridge: vivo 官方 ha_vivohomebridge main 分支
	// domain=vivohomebridge（HA 实体同步 vivo 云，含 aarch64 原生库）。
	// 两者小众/云依赖，入清单可选但不进出厂默认 definst_items。
	"ds_air": {
		ID: "ds_air", Name: "大金空调 DS-AIR（小众，可选）", Domain: "ds_air", Layout: "repo",
		Source: "github.com/mypal/ha-dsair",
		URL:    "https://codeload.github.com/mypal/ha-dsair/zip/refs/heads/master",
	},
	"vivohomebridge": {
		ID: "vivohomebridge", Name: "vivo HomeBridge（小众，可选）", Domain: "vivohomebridge", Layout: "repo",
		Source: "github.com/vivo/ha_vivohomebridge（vivo 官方）",
		URL:    "https://codeload.github.com/vivo/ha_vivohomebridge/zip/refs/heads/main",
	},
}

var definstOrder = []string{"hacs", "xiaomi_miot", "xiaomi_home", "midea_ac_lan", "haier", "bemfa", "ds_air", "vivohomebridge"}

var haConfigDir = envOr("PANEL_HA_CONFIG_DIR", "/mnt/data/supervisor/homeassistant")

type definstState struct {
	Status     string                       `json:"status"` // pending|running|done|partial|failed|disabled
	StartedAt  string                       `json:"startedAt,omitempty"`
	FinishedAt string                       `json:"finishedAt,omitempty"`
	Items      map[string]definstItemResult `json:"items,omitempty"`
	Repos      map[string]definstItemResult `json:"repos,omitempty"` // 加载项仓库（dev4）
	Note       string                       `json:"note,omitempty"`
}

type definstItemResult struct {
	Status string `json:"status"` // installed|exists|failed|skipped
	Detail string `json:"detail,omitempty"`
}

func definstStatePath() string { return filepath.Join(stateDir, "definst-state.json") }

func loadDefinstState() definstState {
	b, err := os.ReadFile(definstStatePath())
	if err == nil {
		var s definstState
		if json.Unmarshal(b, &s) == nil {
			return s
		}
	}
	return definstState{Status: "pending", Items: map[string]definstItemResult{}}
}

func saveDefinstState(s definstState) {
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := definstStatePath() + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil {
		os.Rename(tmp, definstStatePath())
	}
}

func downloadZip(url, proxy string) ([]byte, error) {
	urls := []string{url}
	if proxy != "" {
		urls = []string{proxy + "/" + url, url}
	}
	var lastErr error
	for _, u := range urls {
		for attempt := 1; attempt <= 2; attempt++ {
			client := &http.Client{Timeout: 5 * time.Minute}
			resp, err := client.Get(u)
			if err != nil {
				lastErr = err
				continue
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
			resp.Body.Close()
			if err != nil {
				lastErr = err
				continue
			}
			if resp.StatusCode != 200 {
				lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, u)
				continue
			}
			if len(body) < 4 || !bytes.Equal(body[:2], []byte("PK")) {
				lastErr = fmt.Errorf("下载内容不是 zip（%d 字节）", len(body))
				continue
			}
			return body, nil
		}
	}
	return nil, lastErr
}

// 从 zip 中提取组件目录到 dstDir，校验 manifest.json 的 domain。
func extractComponent(zipBytes []byte, item definstItem, dstDir string) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return err
	}
	prefix := ""
	if item.Layout == "repo" {
		needle := "/custom_components/" + item.Domain + "/"
		found := false
		for _, f := range zr.File {
			if i := strings.Index(f.Name, needle); i >= 0 {
				prefix = f.Name[:i+len(needle)]
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("zip 内找不到 custom_components/%s", item.Domain)
		}
	}
	tmpDir := dstDir + ".tmp-install"
	os.RemoveAll(tmpDir)
	defer os.RemoveAll(tmpDir)
	manifestOK := false
	for _, f := range zr.File {
		if prefix != "" && !strings.HasPrefix(f.Name, prefix) {
			continue
		}
		rel := strings.TrimPrefix(f.Name, prefix)
		if rel == "" || strings.HasSuffix(rel, "/") {
			continue
		}
		// 防 zip 路径穿越
		clean := filepath.Clean(rel)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		target := filepath.Join(tmpDir, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(rc, 128<<20))
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
		if clean == "manifest.json" {
			b, _ := os.ReadFile(target)
			var mf struct {
				Domain string `json:"domain"`
			}
			if json.Unmarshal(b, &mf) == nil && mf.Domain == item.Domain {
				manifestOK = true
			}
		}
	}
	if !manifestOK {
		return fmt.Errorf("manifest.json 缺失或 domain 不是 %s，拒绝安装", item.Domain)
	}
	os.RemoveAll(dstDir)
	if err := os.MkdirAll(filepath.Dir(dstDir), 0755); err != nil {
		return err
	}
	return os.Rename(tmpDir, dstDir)
}

func installDefinstItem(item definstItem, proxy string) definstItemResult {
	dst := filepath.Join(haConfigDir, "custom_components", item.Domain)
	if _, err := os.Stat(filepath.Join(dst, "manifest.json")); err == nil {
		return definstItemResult{Status: "exists", Detail: "已存在，跳过"}
	}
	body, err := downloadZip(item.URL, proxy)
	if err != nil {
		return definstItemResult{Status: "failed", Detail: "下载失败: " + err.Error()}
	}
	if err := extractComponent(body, item, dst); err != nil {
		return definstItemResult{Status: "failed", Detail: "安装失败: " + err.Error()}
	}
	return definstItemResult{Status: "installed", Detail: fmt.Sprintf("已装入 custom_components/%s（%s）", item.Domain, item.Source)}
}

// 首启自动装入口。force=true 时无视 done 状态重跑（面板重试）。
// 任何失败只写状态，不返回非零退出码拖垮启动。
func runFirstbootInstall(force bool) {
	m := loadMarkers()
	st := loadDefinstState()
	if m.Definst != "on" {
		if st.Status == "pending" {
			st.Status = "disabled"
			st.Note = "boot 标记 definst=off，未自动安装"
			saveDefinstState(st)
		}
		fmt.Println("seed-ac3 definst: disabled by marker")
		return
	}
	if st.Status == "done" && !force {
		fmt.Println("seed-ac3 definst: already done, skip")
		return
	}
	// 等 Supervisor 建好 HA 配置目录（首启可能较慢），最多等 10 分钟；
	// 超时也继续：直接建 custom_components，Supervisor 不会清掉它。
	deadline := time.Now().Add(10 * time.Minute)
	for {
		if _, err := os.Stat(haConfigDir); err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Println("seed-ac3 definst: HA config dir not ready, creating custom_components anyway")
			break
		}
		time.Sleep(10 * time.Second)
	}
	st.Status = "running"
	st.StartedAt = time.Now().Format(time.RFC3339)
	if st.Items == nil {
		st.Items = map[string]definstItemResult{}
	}
	saveDefinstState(st)

	failed := 0
	total := len(m.DefinstItems) + len(m.AddonRepos)
	for _, id := range m.DefinstItems {
		item := definstCatalog[id]
		res := installDefinstItem(item, m.GithubProxy)
		st.Items[id] = res
		if res.Status == "failed" {
			failed++
		}
		fmt.Printf("seed-ac3 definst: %s -> %s %s\n", id, res.Status, res.Detail)
		saveDefinstState(st)
	}
	// 加载项仓库预设（dev4）：经 Supervisor API 添加，已存在跳过、
	// 失败记状态不阻塞；与集成共用重试/重置机制。
	if len(m.AddonRepos) > 0 {
		if st.Repos == nil {
			st.Repos = map[string]definstItemResult{}
		}
		for id, res := range addAddonRepos(m.AddonRepos) {
			st.Repos[id] = res
			if res.Status == "failed" {
				failed++
			}
			fmt.Printf("seed-ac3 definst: repo %s -> %s %s\n", id, res.Status, res.Detail)
		}
		saveDefinstState(st)
	}
	st.FinishedAt = time.Now().Format(time.RFC3339)
	switch {
	case total == 0:
		st.Status = "done"
		st.Note = "清单为空"
	case failed == 0:
		st.Status = "done"
		st.Note = "全部完成。集成需在 HA 设置里逐个添加配置；HACS 需在集成页搜索添加；加载项仓库已添加，加载项在 HA 商店按需装。"
	case failed < total:
		st.Status = "partial"
		st.Note = "部分失败，可在 8124 面板重试（多为网络问题）"
	default:
		st.Status = "failed"
		st.Note = "全部失败，可在 8124 面板重试；检查网络或在 boot 标记里填 github_proxy"
	}
	saveDefinstState(st)
	fmt.Println("seed-ac3 definst:", st.Status)
}
