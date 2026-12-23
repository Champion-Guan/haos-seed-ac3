// dev3 对齐快速落地项（自写）：
// - 开机镜像测速选优（冬瓜 autoscan 的等价自写：并发探测公共镜像站，
//   按延迟重排 cn 预置顺序；只重排、不擅自换方案）
// - OTA 自动发现（GitHub Releases + stable.json 版本文件，替代冬瓜
//   自建版本服务；下载后走既有 rauc install 流程）
// - 开机编排自检（boot-check：标记/镜像/网桥/驱动/容器/磁盘逐项核对，
//   结果落 bootcheck.json 并在面板展示）
// - ttyd 网页终端（默认关；面板开启时生成随机口令，basic auth，
//   口令存 overlay 0600；勿映射公网）
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- 镜像测速选优 ----------

type mirrorProbe struct {
	URL string `json:"url"`
	Ms  int64  `json:"ms"` // -1 = 不可达
}

type mirrorScanResult struct {
	At      string                   `json:"at"`
	Groups  map[string][]mirrorProbe `json:"groups"` // docker|ghcr|quay|gcr
	Applied bool                     `json:"applied"`
	Note    string                   `json:"note,omitempty"`
}

func probeURL(url string) int64 {
	client := &http.Client{Timeout: 4 * time.Second}
	start := time.Now()
	// /v2/ 是 registry 探活端点：镜像站通常回 200/401，都算可达
	resp, err := client.Get(strings.TrimSuffix(url, "/") + "/v2/")
	if err != nil {
		return -1
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return -1
	}
	return time.Since(start).Milliseconds()
}

func probeGroup(urls []string) []mirrorProbe {
	out := make([]mirrorProbe, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			out[i] = mirrorProbe{URL: u, Ms: probeURL(u)}
		}(i, u)
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Ms, out[j].Ms
		if a < 0 {
			return false
		}
		if b < 0 {
			return true
		}
		return a < b
	})
	return out
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// scanMirrors 探测当前 cn 预置的全部镜像站；apply=true 且当前方案为
// cn 时按延迟重排并保存（生成文件同步更新，重启或面板立即应用生效）。
func scanMirrors(apply bool) mirrorScanResult {
	preset := mirrorPresets["cn"]
	res := mirrorScanResult{
		At: time.Now().Format("2006-01-02 15:04:05"),
		Groups: map[string][]mirrorProbe{
			"docker": probeGroup(preset.DockerMirrors),
			"ghcr":   probeGroup(splitCSV(preset.GHCR)),
			"quay":   probeGroup(splitCSV(preset.Quay)),
			"gcr":    probeGroup(splitCSV(preset.GCR)),
		},
	}
	if apply {
		cur := loadMirrors()
		if cur.Profile != "cn" {
			res.Note = "当前方案为 " + cur.Profile + "，只测速不重排（不擅自改用户选择）"
		} else {
			urls := func(g string) []string {
				var out []string
				for _, p := range res.Groups[g] {
					out = append(out, p.URL)
				}
				return out
			}
			cur.DockerMirrors = urls("docker")
			cur.GHCR = strings.Join(urls("ghcr"), ",")
			cur.Quay = strings.Join(urls("quay"), ",")
			cur.GCR = strings.Join(urls("gcr"), ",")
			os.MkdirAll(stateDir, 0700)
			b, _ := json.MarshalIndent(cur, "", "  ")
			if os.WriteFile(mirrorPath(), b, 0600) == nil && generateMirrorFiles(cur) == nil {
				res.Applied = true
				res.Note = "已按延迟重排镜像顺序，重启生效（或在镜像源页立即应用）"
			} else {
				res.Note = "重排保存失败"
			}
		}
	}
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(res, "", "  ")
	os.WriteFile(filepath.Join(stateDir, "mirror-scan.json"), b, 0600)
	return res
}

// 开机由 seed-ac3-autoscan.service 调用（docker 启动前，45s 内完成）：
// 仅当标记 autoscan=on 时测速重排；任何失败只记录不阻塞启动。
func runMirrorScanBoot() {
	m := loadMarkers()
	if m.Autoscan != "on" {
		fmt.Println("seed-ac3 autoscan: marker autoscan!=on, skip")
		return
	}
	done := make(chan mirrorScanResult, 1)
	go func() { done <- scanMirrors(true) }()
	select {
	case res := <-done:
		fmt.Printf("seed-ac3 autoscan: applied=%v note=%s groups=%v\n", res.Applied, res.Note, res.Groups)
	case <-time.After(45 * time.Second):
		fmt.Println("seed-ac3 autoscan: timeout 45s, keep existing mirror order")
	}
}

func handleMirrorScan(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		b, err := os.ReadFile(filepath.Join(stateDir, "mirror-scan.json"))
		if err != nil {
			writeJSON(w, 200, map[string]any{"scan": nil})
			return
		}
		var res mirrorScanResult
		json.Unmarshal(b, &res)
		writeJSON(w, 200, map[string]any{"scan": res})
		return
	}
	var req struct {
		Apply    bool   `json:"apply"`
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil {
		writeJSON(w, 400, map[string]string{"error": "请求非法"})
		return
	}
	if req.Apply && !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "应用重排需密码确认"})
		return
	}
	writeJSON(w, 200, map[string]any{"scan": scanMirrors(req.Apply)})
}

// ---------- OTA 自动发现（GitHub Releases） ----------

var otaRepo = envOr("PANEL_OTA_REPO", "Champion-Guan/haos-seed-ac3")

type otaRelease struct {
	Tag     string `json:"tag"`
	Version string `json:"version"`
	Asset   string `json:"asset"`
	URL     string `json:"url"`
	Size    int64  `json:"size"`
	Notes   string `json:"notes,omitempty"`
}

// 查最新 Release：优先读 stable.json 资产直链（版本 JSON，仿官方
// 结构；不走 GitHub API，避免未认证 API 限流），失败再走 API 兜底。
// github_proxy 标记只作用于下载直链。
func checkOTARelease() (*otaRelease, error) {
	if rel, err := checkOTAStableJSON(); err == nil {
		return rel, nil
	}
	return checkOTAReleaseAPI()
}

func checkOTAStableJSON() (*otaRelease, error) {
	base := "https://github.com/" + otaRepo + "/releases/latest/download/"
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(base + "stable.json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("stable.json HTTP %d", resp.StatusCode)
	}
	var data map[string]struct {
		Version string `json:"version"`
		OTA     string `json:"ota"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return nil, err
	}
	for _, v := range data {
		if v.Version == "" || v.OTA == "" {
			continue
		}
		url := v.OTA
		if !strings.HasPrefix(url, "https://") {
			url = base + filepath.Base(url)
		}
		return &otaRelease{
			Tag: "v" + v.Version, Version: v.Version,
			Asset: filepath.Base(url), URL: url,
		}, nil
	}
	return nil, fmt.Errorf("stable.json 无有效条目")
}

func checkOTAReleaseAPI() (*otaRelease, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, _ := http.NewRequest(http.MethodGet,
		"https://api.github.com/repos/"+otaRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "seed-ac3-panel")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("查询 GitHub Release 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("仓库 %s 尚无 Release（或仓库不可见）", otaRepo)
	}
	if resp.StatusCode == 403 {
		return nil, fmt.Errorf("GitHub API 限流（未认证 60 次/小时/IP），且 stable.json 不可达；稍后再试或手动上传 .raucb")
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GitHub API 返回 HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析 Release 失败: %w", err)
	}
	out := &otaRelease{Tag: rel.TagName, Notes: rel.Body}
	out.Version = strings.TrimPrefix(rel.TagName, "v")
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, ".raucb") {
			out.Asset, out.URL, out.Size = a.Name, a.URL, a.Size
		}
	}
	if out.URL == "" {
		return nil, fmt.Errorf("最新 Release %s 没有 .raucb 升级包资产", rel.TagName)
	}
	return out, nil
}

func handleOTACheck(w http.ResponseWriter, r *http.Request) {
	rel, err := checkOTARelease()
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	cur := osRelease()["VERSION_ID"]
	writeJSON(w, 200, map[string]any{
		"current": cur, "latest": rel,
		"updateAvailable": rel.Version != "" && rel.Version != cur,
	})
}

func handleOTADownload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	job, err := startJob("ota-download", func(log, stage func(string)) error {
		rel, err := checkOTARelease()
		if err != nil {
			return err
		}
		url := rel.URL
		if proxy := loadMarkers().GithubProxy; proxy != "" {
			url = proxy + "/" + url
			stage("经 github_proxy 下载 " + rel.Asset)
		} else {
			stage("下载 " + rel.Asset + "（" + humanBytes(uint64(rel.Size)) + "）…")
		}
		client := &http.Client{Timeout: 30 * time.Minute}
		resp, err := client.Get(url)
		if err != nil {
			return fmt.Errorf("下载失败: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("下载失败 HTTP %d", resp.StatusCode)
		}
		dst := filepath.Join(uploadDir(), filepath.Base(rel.Asset))
		tmp := dst + ".part"
		f, err := os.Create(tmp)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(resp.Body, maxUploadOTA))
		f.Close()
		if err != nil {
			os.Remove(tmp)
			return fmt.Errorf("下载中断: %w", err)
		}
		if rel.Size > 0 && n != rel.Size {
			os.Remove(tmp)
			return fmt.Errorf("下载大小不一致（%d != %d），已丢弃", n, rel.Size)
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
		stage("下载完成并校验大小: " + rel.Asset + "，请在系统升级页确认安装")
		info, ierr := runCmd(60*time.Second, "rauc", "info", dst)
		if ierr != nil {
			return fmt.Errorf("rauc info 校验失败（包可能损坏或签名不符）: %v\n%s", ierr, info)
		}
		log("rauc info 校验通过")
		return nil
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "OTA 包下载已开始", "job": job})
}

// ---------- 开机编排自检 ----------

type bootCheckItem struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func runBootCheck() map[string]any {
	items := []bootCheckItem{}
	add := func(name string, ok bool, detail string) {
		items = append(items, bootCheckItem{name, ok, detail})
	}
	m := loadMarkers()
	add("Boot 标记 seed-ac3.txt", m.Source == "file",
		fmt.Sprintf("source=%s zone=%s mirrors=%s definst=%s autoscan=%s port80=%s router_config=%s warnings=%v",
			m.Source, m.Zone, m.Mirrors, m.Definst, m.Autoscan, m.Port80, m.RouterConfig, m.Warnings))
	rc, rcSource := effectiveRouterConfig()
	add("路由配置", validateRouterConfig(rc) == nil,
		fmt.Sprintf("source=%s lan=%s/%d dhcp=%s-%s wan=%s dns=%v",
			rcSource, rc.LanIP, rc.PrefixLen, rc.DHCPStart, rc.DHCPEnd, rc.WANMode, rc.DNSUpstream))
	add("80 端口标记", true, "port80="+m.Port80+map[string]string{
		"off": "（不转发）", "panel": "（转 8124 面板）", "ha": "（转 HA 8123）"}[m.Port80])
	gen := filepath.Join(stateDir, "generated", "docker-daemon.json")
	_, err := os.Stat(gen)
	add("镜像源生成配置", err == nil, "profile="+loadMirrors().Profile+" file="+gen)
	if _, err := net.InterfaceByName("br-lan"); err == nil {
		add("LAN 网桥 br-lan", true, "存在")
	} else {
		add("LAN 网桥 br-lan", false, "不存在（DSA 驱动/口序待真机验证）")
	}
	lan := 0
	for i := 1; i <= 8; i++ {
		if _, err := net.InterfaceByName(fmt.Sprintf("lan%d", i)); err == nil {
			lan++
		}
	}
	add("LAN 口 lan1-8", lan > 0, fmt.Sprintf("已出现 %d/8", lan))
	mods := readFileTrim("/proc/modules")
	add("RTL837x DSA 模块", strings.Contains(mods, "rtl837x"),
		map[bool]string{true: "已加载", false: "未加载（modalias 自加载待真机验证）"}[strings.Contains(mods, "rtl837x")])
	for _, unit := range []string{"docker.service", "haos-supervisor.service", "dnsmasq.service", "seed-ac3-panel.service"} {
		out, _ := runCmd(10*time.Second, "systemctl", "is-active", unit)
		st := strings.TrimSpace(out)
		add("服务 "+unit, st == "active", st)
	}
	if _, err := os.Stat(supervisorSock); err == nil {
		add("Supervisor socket", true, supervisorSock)
	} else {
		add("Supervisor socket", false, "不存在，HA 可能还在启动: "+supervisorSock)
	}
	if d := diskUsage("/mnt/data"); d != nil {
		add("Data 分区空间", true, fmt.Sprintf("可用 %s / %s", d["free"], d["total"]))
	} else {
		add("Data 分区空间", false, "/mnt/data 不可读")
	}
	ds := loadDefinstState()
	add("首启自动装", ds.Status == "done" || ds.Status == "skipped" || ds.Status == "pending",
		"status="+ds.Status+" "+ds.Note)
	_, hasAuth := loadAuth()
	add("面板管理员密码", hasAuth, map[bool]string{true: "已设置", false: "未设置，请尽快在 8124 设置"}[hasAuth])
	okAll := true
	for _, it := range items {
		if !it.OK {
			okAll = false
		}
	}
	return map[string]any{
		"at": time.Now().Format("2006-01-02 15:04:05"), "ok": okAll, "items": items,
	}
}

// 开机由 seed-ac3-bootcheck.service 调用：落 bootcheck.json 供面板/排障。
func runBootCheckCmd() {
	res := runBootCheck()
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(res, "", "  ")
	os.WriteFile(filepath.Join(stateDir, "bootcheck.json"), b, 0600)
	fmt.Printf("seed-ac3 boot-check: ok=%v items=%v\n", res["ok"], res["items"])
}

func handleBootCheck(w http.ResponseWriter, r *http.Request) {
	// 面板里实时跑一遍（比开机快照更新），开机快照留作排障对照
	writeJSON(w, 200, runBootCheck())
}

// ---------- ttyd 网页终端（默认关，带鉴权） ----------

func ttydFlagPath() string  { return filepath.Join(stateDir, "ttyd-enabled") }
func ttydCredPath() string  { return filepath.Join(stateDir, "ttyd-cred") }
func ttydEnabled() bool     { _, err := os.Stat(ttydFlagPath()); return err == nil }

func handleTTYDGet(w http.ResponseWriter, r *http.Request) {
	installed := false
	if _, err := os.Stat("/usr/bin/ttyd"); err == nil {
		installed = true
	}
	writeJSON(w, 200, map[string]any{
		"installed": installed, "enabled": ttydEnabled(), "port": 7681,
	})
}

// 开启：生成随机口令（用户名 panel），写 cred+flag 后启动服务，
// 口令只在本次响应里返回一次。关闭：删 flag 并停服务。
func handleTTYDPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string `json:"action"` // enable|disable|regen
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if _, err := os.Stat("/usr/bin/ttyd"); err != nil {
		writeJSON(w, 400, map[string]string{"error": "镜像未包含 ttyd"})
		return
	}
	switch req.Action {
	case "enable", "regen":
		buf := make([]byte, 12)
		rand.Read(buf)
		pw := hex.EncodeToString(buf)
		os.MkdirAll(stateDir, 0700)
		if err := os.WriteFile(ttydCredPath(), []byte("panel:"+pw+"\n"), 0600); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := os.WriteFile(ttydFlagPath(), []byte("enabled\n"), 0600); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		out, err := runCmd(30*time.Second, "systemctl", "restart", "seed-ac3-ttyd.service")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "ttyd 启动失败: " + err.Error(), "log": out})
			return
		}
		writeJSON(w, 200, map[string]any{
			"message": "网页终端已开启（7681 端口，root shell）。口令只显示这一次，请保存；用完建议关闭，勿映射公网。",
			"user": "panel", "password": pw, "port": 7681,
		})
	case "disable":
		os.Remove(ttydFlagPath())
		out, err := runCmd(30*time.Second, "systemctl", "stop", "seed-ac3-ttyd.service")
		writeJSON(w, 200, map[string]any{
			"message": "网页终端已关闭", "log": out, "error": errStr(err),
		})
	default:
		writeJSON(w, 400, map[string]string{"error": "未知操作"})
	}
}
