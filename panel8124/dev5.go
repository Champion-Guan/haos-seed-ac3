// dev5 收尾对齐（自写实现）：容器细粒度管理、蓝牙状态、DoH 上游、
// 加载项版本管理、系统级代理配置、配网中心（自写可达范围）、
// 独立 CLI（seed-ac3，与面板同源逻辑）。
//
// 边界（如实标注，不假装可用）：
//   - 蓝牙：AC3 无板载蓝牙（DTS 无蓝牙节点、wifi 节点 disabled、
//     PCIe disabled）；镜像含 bluez + btusb 模块，插 USB 蓝牙适配器
//     后走 HA 内置 bluetooth 集成。面板只报状态，不做配对。
//   - 配网中心：官方 BeeconMini 配网中心依赖其专有 AC/AP 协议，
//     本实现不复制官方代码/二进制；只做自写可达部分——LAN 内
//     DHCP 租约/ARP 发现疑似 AP、手工登记 AP、WiFi 配置模板
//     保存/导出、跳转 AP 管理页。SSID/密码自动下发到官方 AP
//     依赖官方协议，做不了，面板明示。
//   - 系统级代理：只持久化配置并生成 shell profile（登录 shell
//     生效）；不劫持 Docker/Supervisor/容器流量（风险评估见
//     FEATURE-PARITY.md），容器内代理仍需各加载项自行配置。
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 容器细粒度管理 ----------

var dockerBin = envOr("PANEL_DOCKER_BIN", "docker")

var containerNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// 停掉这些容器会让 HA/Supervisor 瘫痪，要求危险二次确认。
func isCriticalContainer(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "supervisor") || n == "homeassistant" ||
		strings.HasPrefix(n, "hassio_")
}

func handleContainerAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Action   string `json:"action"` // start|stop|restart|logs|stats
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"` // 危险操作二次确认
		Lines    int    `json:"lines"`
	}
	if readJSON(r, &req) != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式错误"})
		return
	}
	if !containerNameRe.MatchString(req.Name) {
		writeJSON(w, 400, map[string]string{"error": "容器名不合法"})
		return
	}
	switch req.Action {
	case "logs":
		lines := req.Lines
		if lines <= 0 || lines > 1000 {
			lines = 200
		}
		out, err := runCmd(20*time.Second, dockerBin, "logs", "--tail", strconv.Itoa(lines), req.Name)
		writeJSON(w, 200, map[string]any{"log": out, "error": errStr(err)})
	case "stats":
		out, err := runCmd(20*time.Second, dockerBin, "stats", "--no-stream", "--format", "{{json .}}", req.Name)
		writeJSON(w, 200, map[string]any{"stats": strings.TrimSpace(out), "error": errStr(err)})
	case "start", "stop", "restart":
		if !checkPassword(req.Password) {
			writeJSON(w, 403, map[string]string{"error": "密码不正确"})
			return
		}
		if isCriticalContainer(req.Name) && req.Action != "start" && !req.Confirm {
			writeJSON(w, 409, map[string]string{"error": "这是 Supervisor/HA 核心容器，停止/重启会导致 HA 中断；请勾选二次确认后重试"})
			return
		}
		out, err := runCmd(120*time.Second, dockerBin, req.Action, req.Name)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": "docker " + req.Action + " 失败: " + err.Error(), "log": out})
			return
		}
		writeJSON(w, 200, map[string]string{"message": fmt.Sprintf("容器 %s 已%s", req.Name,
			map[string]string{"start": "启动", "stop": "停止", "restart": "重启"}[req.Action])})
	default:
		writeJSON(w, 400, map[string]string{"error": "未知操作"})
	}
}

// ---------- 加载项版本管理（Supervisor API） ----------

func handleAddonsGet(w http.ResponseWriter, r *http.Request) {
	data, err := supCall(http.MethodGet, "/addons", nil, 30*time.Second)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	var parsed struct {
		Addons []map[string]any `json:"addons"`
	}
	if json.Unmarshal(data, &parsed) != nil {
		// 兼容直接返回数组的形态
		var arr []map[string]any
		if json.Unmarshal(data, &arr) == nil {
			parsed.Addons = arr
		}
	}
	if parsed.Addons == nil {
		parsed.Addons = []map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"addons": parsed.Addons})
}

var addonSlugRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func handleAddonUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug     string `json:"slug"`
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if !addonSlugRe.MatchString(req.Slug) {
		writeJSON(w, 400, map[string]string{"error": "加载项 slug 不合法"})
		return
	}
	if !req.Confirm {
		writeJSON(w, 409, map[string]string{"error": "更新加载项会重启该加载项，请二次确认"})
		return
	}
	if _, err := supCall(http.MethodPost, "/addons/"+req.Slug+"/update", map[string]any{}, 30*time.Minute); err != nil {
		writeJSON(w, 502, map[string]string{"error": "更新失败: " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "加载项 " + req.Slug + " 更新完成"})
}

// ---------- 蓝牙状态 ----------

func bluetoothStatus() map[string]any {
	adapters := []map[string]string{}
	entries, _ := os.ReadDir(envOr("PANEL_BT_SYSFS", "/sys/class/bluetooth"))
	for _, e := range entries {
		base := filepath.Join(envOr("PANEL_BT_SYSFS", "/sys/class/bluetooth"), e.Name())
		adapters = append(adapters, map[string]string{
			"name": e.Name(), "address": readFileTrim(filepath.Join(base, "address")),
		})
	}
	unit, _ := runCmd(10*time.Second, "systemctl", "is-active", "bluetooth.service")
	usb := ""
	if out, err := runCmd(10*time.Second, "lsusb"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			l := strings.ToLower(line)
			if strings.Contains(l, "bluetooth") || strings.Contains(l, "csr") {
				usb += line + "\n"
			}
		}
	}
	return map[string]any{
		"onboard": false,
		"note": "AC3 无板载蓝牙（设备树无蓝牙节点、WiFi/PCIe 已禁用）。" +
			"镜像含 bluez 与 btusb 内核模块：插入 USB 蓝牙适配器后，" +
			"在 HA「设置→设备与服务」添加 Bluetooth 集成即可；面板只报状态、不做配对。",
		"adapters": adapters, "bluetoothUnit": strings.TrimSpace(unit),
		"usbBluetooth": strings.TrimSpace(usb),
	}
}

func handleBluetooth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, bluetoothStatus())
}

// ---------- DoH 上游 ----------

// 国内 DoH 源（2026-12-24 本机核实：doh.pub/dns.pub JSON 接口与
// dns.alidns.com wire 格式均返回正常应答；本机出口境外，国内
// 延迟未验）。默认关；开启后 dnsmasq 上游指向本机 DoH 转发器
// 127.0.0.1#5353，转发器失败自动回退普通 DNS 上游。
var dohProviders = map[string]string{
	"alidns": "https://dns.alidns.com/dns-query",
	"dnspod": "https://doh.pub/dns-query",
}

type dohConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
}

func dohPath() string { return filepath.Join(stateDir, "doh.json") }

func loadDoH() dohConfig {
	b, err := os.ReadFile(dohPath())
	if err == nil {
		var c dohConfig
		if json.Unmarshal(b, &c) == nil {
			if _, ok := dohProviders[c.Provider]; !ok {
				c.Provider = "alidns"
			}
			return c
		}
	}
	return dohConfig{Enabled: false, Provider: "alidns"} // 默认关
}

func handleDoHGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"config": loadDoH(), "providers": dohProviders,
		"note": "默认关。开启后 LAN 的 DNS 查询经本机转发器走 DoH（加密），失败自动回退普通上游；关闭即回退 dnsmasq 普通上游。保存后重启 dnsmasq 生效（面板自动执行）。"})
}

func handleDoHPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		dohConfig
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if _, ok := dohProviders[req.Provider]; !ok {
		writeJSON(w, 400, map[string]string{"error": "未知 DoH 源"})
		return
	}
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(req.dohConfig, "", "  ")
	if err := os.WriteFile(dohPath(), b, 0600); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// 重新生成 dnsmasq 配置（上游随 DoH 开关切换）并重启 dnsmasq
	c, _ := effectiveRouterConfig()
	if err := generateRouterFiles(c); err != nil {
		writeJSON(w, 500, map[string]string{"error": "已保存但生成 dnsmasq 配置失败: " + err.Error()})
		return
	}
	msg := "DoH 配置已保存"
	if os.Getenv("PANEL_NO_SYSTEMCTL") != "1" {
		if out, err := runCmd(30*time.Second, "systemctl", "restart", "seed-ac3-doh.service", "dnsmasq.service"); err != nil {
			msg += "，但重启服务失败（重启设备后生效）: " + err.Error() + " " + strings.TrimSpace(out)
		} else {
			msg += "并已重启 dnsmasq 生效"
		}
	}
	writeJSON(w, 200, map[string]string{"message": msg})
}

// dohProxy: UDP 127.0.0.1:5353 转发器。DoH 开时走 RFC8484 wire
// 格式 POST；关/失败时回退普通 DNS 上游（路由配置的 DNSUpstream）。
func runDoHProxy() {
	addr := envOr("PANEL_DOH_ADDR", "127.0.0.1:5353")
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed-ac3 doh-proxy listen:", err)
		os.Exit(1)
	}
	fmt.Println("seed-ac3 doh-proxy listening on", addr)
	buf := make([]byte, 4096)
	for {
		n, client, err := pc.ReadFrom(buf)
		if err != nil {
			continue
		}
		query := append([]byte(nil), buf[:n]...)
		go func() {
			resp := resolveViaDoHOrFallback(query)
			if resp != nil {
				if _, err := pc.WriteTo(resp, client); err != nil {
					fmt.Println("seed-ac3 doh-proxy: 回写失败:", err)
				}
			} else {
				fmt.Println("seed-ac3 doh-proxy: 解析无应答（DoH 与回退均失败）")
			}
		}()
	}
}

func resolveViaDoHOrFallback(query []byte) []byte {
	cfg := loadDoH()
	if cfg.Enabled {
		if resp, err := dohQuery(dohProviders[cfg.Provider], query); err == nil && len(resp) > 0 {
			return resp
		} else if err != nil {
			fmt.Println("seed-ac3 doh-proxy: DoH 失败回退普通 DNS:", err)
		}
	}
	c, _ := effectiveRouterConfig()
	for _, up := range c.DNSUpstream {
		conn, err := net.DialTimeout("udp", net.JoinHostPort(up, "53"), 3*time.Second)
		if err != nil {
			continue
		}
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		conn.Write(query)
		resp := make([]byte, 4096)
		n, err := conn.Read(resp)
		conn.Close()
		if err == nil && n > 0 {
			return resp[:n]
		}
	}
	return nil
}

func dohQuery(endpoint string, query []byte) ([]byte, error) {
	// 测试可注入 PANEL_DOH_ENDPOINT 指向 mock
	if v := os.Getenv("PANEL_DOH_ENDPOINT"); v != "" {
		endpoint = v
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("DoH HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 65535))
}

var _ = base64.RawURLEncoding // 保留：GET 方式 DoH 编码备用

// ---------- 系统级代理（持久化配置，范围受限） ----------

type proxyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"` // http://host:port
	NoProxy string `json:"noProxy"`
}

func proxyPath() string { return filepath.Join(stateDir, "proxy.json") }

func loadProxy() proxyConfig {
	b, err := os.ReadFile(proxyPath())
	if err == nil {
		var c proxyConfig
		if json.Unmarshal(b, &c) == nil {
			return c
		}
	}
	return proxyConfig{NoProxy: "localhost,127.0.0.1,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12"}
}

// 生成 shell profile 片段（开机由 seed-ac3-proxy.service bind 到
// /etc/profile.d/seed-ac3-proxy.sh）。只影响登录 shell 与手动
// source 的程序；不改 Docker daemon/Supervisor/容器（见文档风险评估）。
func generateProxyFiles(c proxyConfig) error {
	gen := filepath.Join(stateDir, "generated")
	if err := os.MkdirAll(gen, 0755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# SEED AC3 系统代理（面板生成，勿手改）\n")
	if c.Enabled && c.URL != "" {
		for _, k := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY"} {
			fmt.Fprintf(&b, "export %s=%q\n", k, c.URL)
		}
		fmt.Fprintf(&b, "export no_proxy=%q\nexport NO_PROXY=%q\n", c.NoProxy, c.NoProxy)
	} else {
		b.WriteString("# 代理已关闭\nunset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY\n")
	}
	return os.WriteFile(filepath.Join(gen, "seed-ac3-proxy.sh"), []byte(b.String()), 0644)
}

func handleProxyGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"config": loadProxy(),
		"note": "范围：持久化配置 + 登录 shell 环境变量（SSH/ttyd 重新登录生效）。不劫持 Docker/Supervisor/容器流量——改 daemon 代理需重启 Docker 且可能让 Supervisor 拉镜像走错路，风险大不做；容器内代理请在各加载项内配置。GitHub 下载代理另见标记 github_proxy。"})
}

func handleProxyPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		proxyConfig
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	c := req.proxyConfig
	c.URL = strings.TrimSpace(c.URL)
	if c.Enabled {
		u, err := url.Parse(c.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeJSON(w, 400, map[string]string{"error": "代理地址须为 http(s)://host:port"})
			return
		}
	}
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := os.WriteFile(proxyPath(), b, 0600); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := generateProxyFiles(c); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "代理配置已保存，SSH/ttyd 重新登录后生效（容器不受影响）"})
}

// 开机子命令：生成 profile 并 bind 覆盖（失败只告警不阻塞）。
func runApplyProxy() {
	if err := generateProxyFiles(loadProxy()); err != nil {
		fmt.Println("seed-ac3 proxy: 警告:", err)
		return
	}
	if os.Getenv("PANEL_ROUTER_BIND") == "0" {
		return
	}
	src := filepath.Join(stateDir, "generated", "seed-ac3-proxy.sh")
	dst := envOr("PANEL_PROXY_TARGET", "/etc/profile.d/seed-ac3-proxy.sh")
	if err := bindMountFile(src, dst); err != nil {
		fmt.Println("seed-ac3 proxy: 警告:", err)
	}
}

// ---------- 配网中心（自写可达范围） ----------

type apRecord struct {
	Name  string `json:"name"`
	IP    string `json:"ip"`
	MAC   string `json:"mac,omitempty"`
	Note  string `json:"note,omitempty"`
	Group string `json:"group,omitempty"` // dev6：所属分组名，空=默认分组
}

// dev6 扩：双频参数 + 主/访客/IoT 三 SSID（对齐官方配网模型
// 的可见参数面；自动下发走 CSDP 专有协议，仍做不了）。
type wifiProfile struct {
	SSID       string `json:"ssid"`
	Password   string `json:"password,omitempty"` // 仅落盘 0600，API 不回显明文
	Encryption string `json:"encryption"`         // wpa2|wpa3|wpa2wpa3|open
	Band       string `json:"band"`               // 2.4|5|dual
	Channel    string `json:"channel,omitempty"`
	Hidden     bool   `json:"hidden"`
	// 双频射频参数（模板值，手工填入 AP）
	Ch24  string `json:"ch24,omitempty"`
	Pow24 string `json:"pow24,omitempty"`
	Bw24  string `json:"bw24,omitempty"` // 20|40
	Ch5   string `json:"ch5,omitempty"`
	Pow5  string `json:"pow5,omitempty"`
	Bw5   string `json:"bw5,omitempty"` // 20|40|80|160
	// 访客 SSID
	GuestEnabled    bool   `json:"guestEnabled"`
	GuestSSID       string `json:"guestSsid,omitempty"`
	GuestPassword   string `json:"guestPassword,omitempty"`
	GuestEncryption string `json:"guestEncryption,omitempty"`
	GuestHidden     bool   `json:"guestHidden"`
	// IoT SSID（默认隐藏；配网模式开启后自动关闭分钟数）
	IoTEnabled       bool   `json:"iotEnabled"`
	IoTSSID          string `json:"iotSsid,omitempty"`
	IoTPassword      string `json:"iotPassword,omitempty"`
	IoTEncryption    string `json:"iotEncryption,omitempty"`
	IoTHidden        bool   `json:"iotHidden"`
	IoTPairingWindow int    `json:"iotPairingWindow,omitempty"` // 分钟，默认 15
}

type apCenterState struct {
	APs     []apRecord  `json:"aps"`
	Profile wifiProfile `json:"profile"`
	// dev6
	Groups        []apGroup         `json:"groups,omitempty"`
	TerminalNotes map[string]string `json:"terminalNotes,omitempty"` // MAC -> 备注
	Firmware      []fwRecord        `json:"firmware,omitempty"`
}

func apCenterPath() string { return filepath.Join(stateDir, "ap-center.json") }

func loadAPCenter() apCenterState {
	b, err := os.ReadFile(apCenterPath())
	if err == nil {
		var s apCenterState
		if json.Unmarshal(b, &s) == nil {
			if s.APs == nil {
				s.APs = []apRecord{}
			}
			return s
		}
	}
	return apCenterState{APs: []apRecord{}, Profile: wifiProfile{Encryption: "wpa2wpa3", Band: "dual"}}
}

func saveAPCenter(s apCenterState) error {
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(apCenterPath(), b, 0600)
}

// 从 DHCP 租约 + ARP 表发现 LAN 设备，主机名含 ap/wifi/beecon
// 等关键词的标为疑似 AP（仅提示，不冒充官方发现协议）。
func discoverLANDevices() []map[string]any {
	seen := map[string]map[string]any{}
	for _, p := range []string{"/var/lib/misc/dnsmasq.leases", "/var/lib/dnsmasq/dnsmasq.leases", "/run/dnsmasq.leases"} {
		for _, line := range strings.Split(readFileTrim(p), "\n") {
			f := strings.Fields(line)
			if len(f) >= 4 {
				seen[f[2]] = map[string]any{"ip": f[2], "mac": f[1], "name": f[3], "source": "dhcp"}
			}
		}
		if len(seen) > 0 {
			break
		}
	}
	for _, line := range strings.Split(readFileTrim("/proc/net/arp"), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) >= 4 && f[3] != "00:00:00:00:00:00" {
			if _, ok := seen[f[0]]; !ok {
				seen[f[0]] = map[string]any{"ip": f[0], "mac": f[3], "name": "", "source": "arp"}
			}
		}
	}
	keywords := []string{"ap", "wifi", "beecon", "wlan", "router", "mesh", "eap", "uap"}
	out := []map[string]any{}
	for _, d := range seen {
		name := strings.ToLower(fmt.Sprint(d["name"]))
		likely := false
		for _, k := range keywords {
			if strings.Contains(name, k) {
				likely = true
			}
		}
		d["likelyAP"] = likely
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]["ip"]) < fmt.Sprint(out[j]["ip"]) })
	return out
}

const apCenterBoundary = "自写配网中心：可发现 LAN 内设备/疑似 AP、登记 AP、保存 WiFi 配置模板并导出、跳转 AP 管理页。" +
	"把 SSID/密码自动下发到 BeeconMini 官方 AP 依赖官方专有 AC/AP 协议，本实现不复制官方代码、也做不了自动下发——" +
	"请用导出的配置在 AP 管理页手工填入，或继续用官方配网中心下发。"

func handleAPCenterGet(w http.ResponseWriter, r *http.Request) {
	s := loadAPCenter()
	prof := stripProfilePasswords(s.Profile)
	writeJSON(w, 200, map[string]any{
		"aps": s.APs, "profile": prof, "passwordSet": s.Profile.Password != "",
		"guestPasswordSet": s.Profile.GuestPassword != "",
		"iotPasswordSet":   s.Profile.IoTPassword != "",
		"discovered":       discoverLANDevices(), "boundary": apCenterBoundary,
	})
}

func handleAPCenterPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string      `json:"action"` // save-profile|add-ap|remove-ap
		Profile  wifiProfile `json:"profile"`
		AP       apRecord    `json:"ap"`
		Password string      `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	s := loadAPCenter()
	switch req.Action {
	case "save-profile":
		p := req.Profile
		// 留空不改已存密码（主/访客/IoT）
		if p.Password == "" {
			p.Password = s.Profile.Password
		}
		if p.GuestPassword == "" {
			p.GuestPassword = s.Profile.GuestPassword
		}
		if p.IoTPassword == "" {
			p.IoTPassword = s.Profile.IoTPassword
		}
		if msg := validateWifiProfile(&p); msg != "" {
			writeJSON(w, 400, map[string]string{"error": msg})
			return
		}
		s.Profile = p
	case "add-ap":
		if net.ParseIP(strings.TrimSpace(req.AP.IP)) == nil {
			writeJSON(w, 400, map[string]string{"error": "AP IP 不合法"})
			return
		}
		req.AP.IP = strings.TrimSpace(req.AP.IP)
		found := false
		for i := range s.APs {
			if s.APs[i].IP == req.AP.IP {
				s.APs[i] = req.AP
				found = true
			}
		}
		if !found {
			s.APs = append(s.APs, req.AP)
		}
	case "remove-ap":
		kept := s.APs[:0]
		for _, a := range s.APs {
			if a.IP != req.AP.IP {
				kept = append(kept, a)
			}
		}
		s.APs = kept
	default:
		writeJSON(w, 400, map[string]string{"error": "未知操作"})
		return
	}
	if err := saveAPCenter(s); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "已保存"})
}

// 导出 WiFi 配置（JSON，含密码——需密码确认，下载后妥善保管）。
func handleAPCenterExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	s := loadAPCenter()
	w.Header().Set("Content-Disposition", "attachment; filename=seed-ac3-wifi-profile.json")
	writeJSON(w, 200, map[string]any{"profile": s.Profile, "aps": s.APs,
		"groups": s.Groups, "firmware": s.Firmware,
		"note": "手工填入各 AP 管理页；自动下发依赖官方 CSDP 专有协议，本面板做不了。"})
}

// ---------- 独立 CLI：seed-ac3（与面板同源逻辑） ----------

func runCLI(args []string) int {
	if len(args) == 0 {
		args = []string{"help"}
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Println(`seed-ac3 — SEED AC3 命令行（与 8124 面板同源）
用法: seed-ac3 <命令>
  status            系统/版本/HA 可达状态
  network           网口与 DHCP 租约
  containers        容器列表（start|stop|restart|logs|stats <名>）
  addons            已装加载项与可用更新（update <slug> --yes）
  mirrors           当前镜像源
  doh               DoH 状态（on|off [alidns|dnspod]）
  proxy             系统代理状态
  bluetooth         蓝牙状态（无板载，USB 适配器路径）
  ap                配网中心：发现/登记 AP/分组/固件登记/WiFi 模板（不含密码）
  terminals         LAN 终端列表（备注/在线状态）
  diag              网络诊断（网关/互联网/DNS/冲突/HA）
  poe               PoE 网口与温度/风扇状态（待真机验证）
  ota-check         在线检查 OTA 更新（只查不装）
  logs [unit]       系统日志（默认全部，200 行）`)
		return 0
	case "status":
		fmt.Printf("版本: %s (%s)\n主机: %s\n内核: %s\n",
			osRelease()["VERSION_ID"], osRelease()["VARIANT_ID"],
			readFileTrim("/etc/hostname"), readFileTrim("/proc/sys/kernel/osrelease"))
		if _, err := net.DialTimeout("tcp", "127.0.0.1:8123", 2*time.Second); err == nil {
			fmt.Println("HA 8123: 可达")
		} else {
			fmt.Println("HA 8123: 未就绪")
		}
		return 0
	case "network":
		out, _ := runCmd(10*time.Second, "ip", "-brief", "addr")
		fmt.Print(out)
		for _, d := range discoverLANDevices() {
			fmt.Printf("租约/ARP: %s %s %s\n", d["ip"], d["mac"], d["name"])
		}
		return 0
	case "containers":
		if len(args) >= 3 && (args[1] == "start" || args[1] == "stop" || args[1] == "restart" || args[1] == "logs" || args[1] == "stats") {
			if !containerNameRe.MatchString(args[2]) {
				fmt.Fprintln(os.Stderr, "容器名不合法")
				return 1
			}
			if isCriticalContainer(args[2]) && args[1] != "start" && args[1] != "logs" && args[1] != "stats" {
				yes := len(args) > 3 && args[3] == "--yes"
				if !yes {
					fmt.Fprintln(os.Stderr, "核心容器操作需加 --yes 二次确认")
					return 1
				}
			}
			cliArgs := []string{args[1]}
			if args[1] == "logs" {
				cliArgs = append(cliArgs, "--tail", "200")
			}
			if args[1] == "stats" {
				cliArgs = append(cliArgs, "--no-stream")
			}
			cliArgs = append(cliArgs, args[2])
			out, err := runCmd(120*time.Second, dockerBin, cliArgs...)
			fmt.Print(out)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		}
		out, err := runCmd(15*time.Second, dockerBin, "ps", "-a", "--format", "{{.Names}}\t{{.Image}}\t{{.Status}}")
		fmt.Print(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "addons":
		if len(args) >= 3 && args[1] == "update" {
			if !addonSlugRe.MatchString(args[2]) || !(len(args) > 3 && args[3] == "--yes") {
				fmt.Fprintln(os.Stderr, "用法: seed-ac3 addons update <slug> --yes")
				return 1
			}
			if _, err := supCall(http.MethodPost, "/addons/"+args[2]+"/update", map[string]any{}, 30*time.Minute); err != nil {
				fmt.Fprintln(os.Stderr, "更新失败:", err)
				return 1
			}
			fmt.Println("更新完成:", args[2])
			return 0
		}
		data, err := supCall(http.MethodGet, "/addons", nil, 30*time.Second)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		var parsed struct {
			Addons []map[string]any `json:"addons"`
		}
		json.Unmarshal(data, &parsed)
		for _, a := range parsed.Addons {
			upd := ""
			if a["update_available"] == true {
				upd = fmt.Sprintf(" → 可更新 %v", a["version_latest"])
			}
			fmt.Printf("%v\t%v\t%v%s\n", a["slug"], a["name"], a["version"], upd)
		}
		return 0
	case "mirrors":
		m := loadMirrors()
		fmt.Printf("方案: %s\nDocker Hub: %v\nghcr: %s\n", m.Profile, m.DockerMirrors, m.GHCR)
		return 0
	case "doh":
		if len(args) >= 2 && (args[1] == "on" || args[1] == "off") {
			cfg := loadDoH()
			cfg.Enabled = args[1] == "on"
			if len(args) > 2 {
				if _, ok := dohProviders[args[2]]; !ok {
					fmt.Fprintln(os.Stderr, "未知 DoH 源，可选 alidns|dnspod")
					return 1
				}
				cfg.Provider = args[2]
			}
			os.MkdirAll(stateDir, 0700)
			b, _ := json.MarshalIndent(cfg, "", "  ")
			if err := os.WriteFile(dohPath(), b, 0600); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			c, _ := effectiveRouterConfig()
			generateRouterFiles(c)
			fmt.Printf("DoH 已%s（%s），重启 dnsmasq 后生效: systemctl restart seed-ac3-doh dnsmasq\n",
				map[bool]string{true: "开启", false: "关闭"}[cfg.Enabled], cfg.Provider)
			return 0
		}
		cfg := loadDoH()
		fmt.Printf("DoH: enabled=%v provider=%s (%s)\n", cfg.Enabled, cfg.Provider, dohProviders[cfg.Provider])
		return 0
	case "proxy":
		c := loadProxy()
		fmt.Printf("enabled=%v url=%s noProxy=%s\n（仅登录 shell 生效，容器不受影响）\n", c.Enabled, c.URL, c.NoProxy)
		return 0
	case "bluetooth":
		b, _ := json.MarshalIndent(bluetoothStatus(), "", "  ")
		fmt.Println(string(b))
		return 0
	case "ap":
		s := loadAPCenter()
		fmt.Println(apCenterBoundary)
		fmt.Printf("WiFi 模板: SSID=%q 加密=%s 频段=%s（密码已%s）\n",
			s.Profile.SSID, s.Profile.Encryption, s.Profile.Band,
			map[bool]string{true: "设置", false: "未设置"}[s.Profile.Password != ""])
		if s.Profile.GuestEnabled {
			fmt.Printf("访客 SSID: %q 隐藏=%v\n", s.Profile.GuestSSID, s.Profile.GuestHidden)
		}
		if s.Profile.IoTEnabled {
			fmt.Printf("IoT SSID: %q 隐藏=%v 配网窗口=%d分钟\n",
				s.Profile.IoTSSID, s.Profile.IoTHidden, s.Profile.IoTPairingWindow)
		}
		for _, g := range s.Groups {
			fmt.Printf("分组: %s 模板SSID=%q %s\n", g.Name, g.Profile.SSID, g.Note)
		}
		for _, a := range s.APs {
			fmt.Printf("登记 AP: %s %s 组=%s %s\n", a.Name, a.IP, a.Group, a.Note)
		}
		for _, f := range s.Firmware {
			fmt.Printf("固件登记: %s %s %s（只登记不下发）\n", f.Model, f.Version, f.File)
		}
		for _, d := range discoverLANDevices() {
			mark := ""
			if d["likelyAP"] == true {
				mark = " [疑似AP]"
			}
			fmt.Printf("发现: %s %s %s%s\n", d["ip"], d["mac"], d["name"], mark)
		}
		return 0
	case "terminals":
		s := loadAPCenter()
		for _, t := range terminalList(s) {
			fmt.Printf("%s\t%s\t%s\t在线=%v\t备注=%s\n",
				t["ip"], t["mac"], t["name"], t["online"], t["note"])
		}
		return 0
	case "diag":
		for _, it := range runNetDiag() {
			fmt.Printf("[%s] %s: %s\n", it.Level, it.Name, it.Detail)
		}
		return 0
	case "poe":
		b, _ := json.MarshalIndent(poeTempStatus(), "", "  ")
		fmt.Println(string(b))
		return 0
	case "ota-check":
		rel, err := checkOTARelease()
		info := map[string]any{"current": osRelease()["VERSION_ID"], "latest": rel}
		if err != nil {
			fmt.Fprintln(os.Stderr, "检查失败:", err)
			return 1
		}
		b, _ := json.MarshalIndent(info, "", "  ")
		fmt.Println(string(b))
		return 0
	case "logs":
		unit := ""
		if len(args) > 1 {
			unit = logUnits[args[1]]
		}
		jargs := []string{"--no-pager", "-o", "short-iso", "-n", "200"}
		if unit != "" {
			jargs = append(jargs, "-u", unit)
		}
		out, err := runCmd(20*time.Second, "journalctl", jargs...)
		fmt.Print(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "未知命令，试试 seed-ac3 help")
		return 1
	}
}
