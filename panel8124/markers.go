// Boot 分区标记文件 seed-ac3.txt：改标记改行为，免重编镜像。
// 做法借鉴冬瓜HAOS 的 zone/definst 标记思路，格式与实现全部自写。
//
// 为什么叫 .txt：HAOS 的 rauc-hook 在 OTA 时备份/恢复 boot 分区 *.txt，
// 标记文件因此能跨 OTA 保留。FAT 分区，刷机前在电脑上也能直接改。
//
// 安全默认：文件缺失/损坏/取值非法时逐项回退官方源、不自动装，
// 绝不因标记问题起不来。镜像出厂自带一份 cn/on 的标记文件。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var bootDir = envOr("PANEL_BOOT_DIR", "/mnt/boot")

func markerPath() string { return filepath.Join(bootDir, "seed-ac3.txt") }

// 安全默认（标记缺失/损坏时）
var safeMarkers = markers{
	Zone: "global", Mirrors: "official", Definst: "off",
	DefinstItems: nil, Lang: "zh-CN", Autoscan: "off",
	Port80: "off", AddonRepos: nil, RouterConfig: "panel",
}

// 出厂默认（写入镜像 boot 分区的 seed-ac3.txt 内容与此一致）
var factoryMarkers = markers{
	Zone: "cn", Mirrors: "cn", Definst: "on",
	DefinstItems: []string{"hacs", "xiaomi_miot", "xiaomi_home", "midea_ac_lan", "haier", "bemfa"},
	Lang:         "zh-CN", Autoscan: "on",
	Port80: "off", AddonRepos: []string{"community", "zigbee2mqtt", "alexbelgium", "scrypted", "frigate", "go2rtc"},
	RouterConfig: "panel",
}

type markers struct {
	Zone         string   `json:"zone"`         // cn | global
	Mirrors      string   `json:"mirrors"`      // cn | official（面板手动设置过镜像后以面板为准）
	Definst      string   `json:"definst"`      // on | off 首启自动装总开关
	DefinstItems []string `json:"definstItems"` // 要装的清单 id，见 definst.go
	Lang         string   `json:"lang"`         // zh-CN | en（面板语言）
	GithubProxy  string   `json:"githubProxy"`  // 可选，GitHub 下载代理前缀，空=直连
	Autoscan     string   `json:"autoscan"`     // on|off 开机镜像测速选优（dev3）
	Port80       string   `json:"port80"`       // off|panel|ha 80 端口归属（dev4，默认 off）
	AddonRepos   []string `json:"addonRepos"`   // 首装添加的加载项仓库 id，见 addonrepos.go（dev4）
	RouterConfig string   `json:"routerConfig"` // panel|factory 路由配置来源（dev4 防失联）
	Source       string   `json:"source"`       // file | safe-default
	Warnings     []string `json:"warnings,omitempty"`
}

func loadMarkers() markers {
	m := safeMarkers
	m.Source = "safe-default"
	b, err := os.ReadFile(markerPath())
	if err != nil {
		m.Warnings = append(m.Warnings, "标记文件不存在，使用安全默认（官方源、不自动装）")
		return m
	}
	m.Source = "file"
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			m.Warnings = append(m.Warnings, "无法解析的行已忽略: "+line)
			continue
		}
		k = strings.TrimSpace(strings.ToLower(k))
		v = strings.TrimSpace(v)
		seen[k] = true
		switch k {
		case "zone":
			if v == "cn" || v == "global" {
				m.Zone = v
			} else {
				m.Warnings = append(m.Warnings, "zone 取值非法已回退 global: "+v)
			}
		case "mirrors":
			if v == "cn" || v == "official" {
				m.Mirrors = v
			} else {
				m.Warnings = append(m.Warnings, "mirrors 取值非法已回退 official: "+v)
			}
		case "definst":
			if v == "on" || v == "off" {
				m.Definst = v
			} else {
				m.Warnings = append(m.Warnings, "definst 取值非法已回退 off: "+v)
			}
		case "definst_items":
			var items []string
			for _, id := range strings.Split(v, ",") {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				if _, ok := definstCatalog[id]; ok {
					items = append(items, id)
				} else {
					m.Warnings = append(m.Warnings, "未知自动装项已忽略: "+id)
				}
			}
			m.DefinstItems = items
		case "lang":
			if v == "zh-CN" || v == "en" {
				m.Lang = v
			} else {
				m.Warnings = append(m.Warnings, "lang 取值非法已回退 zh-CN: "+v)
			}
		case "autoscan":
			if v == "on" || v == "off" {
				m.Autoscan = v
			} else {
				m.Warnings = append(m.Warnings, "autoscan 取值非法已回退 off: "+v)
			}
		case "port80":
			if v == "off" || v == "panel" || v == "ha" {
				m.Port80 = v
			} else {
				m.Warnings = append(m.Warnings, "port80 取值非法已回退 off: "+v)
			}
		case "addon_repos":
			var repos []string
			for _, id := range strings.Split(v, ",") {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				if _, ok := addonRepoCatalog[id]; ok {
					repos = append(repos, id)
				} else {
					m.Warnings = append(m.Warnings, "未知加载项仓库已忽略: "+id)
				}
			}
			m.AddonRepos = repos
		case "router_config":
			if v == "panel" || v == "factory" {
				m.RouterConfig = v
			} else {
				m.Warnings = append(m.Warnings, "router_config 取值非法已回退 panel: "+v)
			}
		case "github_proxy":
			if v == "" || strings.HasPrefix(v, "https://") {
				m.GithubProxy = strings.TrimSuffix(v, "/")
			} else {
				m.Warnings = append(m.Warnings, "github_proxy 必须以 https:// 开头，已忽略")
			}
		default:
			m.Warnings = append(m.Warnings, "未知键已忽略: "+k)
		}
	}
	// definst=on 但没写清单时用出厂清单
	if m.Definst == "on" && !seen["definst_items"] {
		m.DefinstItems = factoryMarkers.DefinstItems
	}
	if m.Definst == "on" && !seen["addon_repos"] {
		m.AddonRepos = factoryMarkers.AddonRepos
	}
	return m
}

func renderMarkers(m markers) string {
	return fmt.Sprintf(`# SEED AC3 标记文件：改这里即可改开机行为，免重编镜像。
# 改完重启生效。文件缺失/损坏时系统回退安全默认（官方源、不自动装）。
# 本文件在 boot 分区，OTA 升级时会保留；刷机前在电脑上也能改。
#
# zone=cn|global            区域（影响默认镜像与预设）
# mirrors=cn|official       镜像源默认（8124 面板里手动改过后以面板为准）
# definst=on|off            首启自动装集成总开关
# definst_items=...         自动装清单，逗号分隔，可选:
#                           hacs,xiaomi_miot,xiaomi_home,midea_ac_lan,haier,bemfa
#                           小众可选（默认不装）: ds_air,vivohomebridge
#                           （涂鸦为 HA 内置集成，无需安装）
# lang=zh-CN|en             8124 面板语言
# github_proxy=             可选，GitHub 下载代理前缀，如 https://ghfast.top
#                           留空为直连 github.com
# autoscan=on|off           开机镜像测速选优（docker 启动前，45 秒超时）
# port80=off|panel|ha       80 端口归属：off 不转发（默认）/panel 转
#                           8124 面板/ha 转 HA 8123。注意与占 80 的
#                           加载项或其他服务冲突时会绑定失败。
# addon_repos=...           首装添加的加载项仓库（definst=on 时），
#                           可选: community,zigbee2mqtt,alexbelgium,scrypted,frigate,go2rtc
#                           留空为不加。只加仓库，不自动装加载项。
# router_config=panel|factory
#                           路由配置来源：panel 用面板保存的配置
#                           （默认）；factory 强制出厂网段
#                           192.168.50.1/24（改网段失联时改这里恢复）
zone=%s
mirrors=%s
definst=%s
definst_items=%s
lang=%s
github_proxy=%s
autoscan=%s
port80=%s
addon_repos=%s
router_config=%s
`, m.Zone, m.Mirrors, m.Definst, strings.Join(m.DefinstItems, ","), m.Lang, m.GithubProxy, m.Autoscan,
		m.Port80, strings.Join(m.AddonRepos, ","), m.RouterConfig)
}

func saveMarkers(m markers) error {
	if err := os.MkdirAll(bootDir, 0755); err != nil {
		return err
	}
	tmp := markerPath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(renderMarkers(m)), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, markerPath()); err != nil {
		return err
	}
	if f, err := os.Open(bootDir); err == nil {
		f.Sync()
		f.Close()
	}
	return nil
}

// 开机早期由 seed-ac3-markers.service 调用：解析标记、落一份生效快照
// 到 overlay 供面板/排障查看。任何失败只记录不退出非零，避免拖垮启动。
func runBootMarkers() {
	m := loadMarkers()
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(m, "", "  ")
	os.WriteFile(filepath.Join(stateDir, "markers-effective.json"), b, 0600)
	fmt.Printf("seed-ac3 markers: source=%s zone=%s mirrors=%s definst=%s items=%v lang=%s port80=%s addon_repos=%v router_config=%s warnings=%v\n",
		m.Source, m.Zone, m.Mirrors, m.Definst, m.DefinstItems, m.Lang, m.Port80, m.AddonRepos, m.RouterConfig, m.Warnings)
}
