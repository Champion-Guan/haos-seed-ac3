// dev6 配网中心可补项（自写，依据 beeconmini-analysis/REPORT.md）：
// WiFi 模板扩三 SSID/双频、AP 分组（模板按组关联）、终端列表/备注、
// 网络诊断、固件仓库登记、PoE/温度状态。SSID/密码/射频自动下发、
// 信道优化、漫游策略、AP 固件自动升级走官方 CSDP 专有协议，
// 本实现不复制官方代码、做不了，面板明示。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type apGroup struct {
	Name    string      `json:"name"`
	Note    string      `json:"note,omitempty"`
	Profile wifiProfile `json:"profile"` // 该组关联的 WiFi 模板
}

type fwRecord struct {
	Model   string `json:"model"`
	Version string `json:"version"`
	File    string `json:"file,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Note    string `json:"note,omitempty"`
	AddedAt string `json:"addedAt"`
}

func stripProfilePasswords(p wifiProfile) wifiProfile {
	p.Password, p.GuestPassword, p.IoTPassword = "", "", ""
	return p
}

func validEnc(e string) bool {
	switch e {
	case "wpa2", "wpa3", "wpa2wpa3", "open", "":
		return true
	}
	return false
}

func validateSSIDPw(label, ssid, pw, enc string, required bool) string {
	if ssid == "" {
		if required {
			return label + " SSID 不能为空"
		}
		return ""
	}
	if len(ssid) > 32 {
		return label + " SSID 须为 1–32 字符"
	}
	if !validEnc(enc) {
		return label + " 加密类型不合法"
	}
	if enc != "open" && pw != "" && (len(pw) < 8 || len(pw) > 63) {
		return label + " 密码须为 8–63 字符"
	}
	return ""
}

// 校验并补默认值；返回错误文案，空=通过。
func validateWifiProfile(p *wifiProfile) string {
	if msg := validateSSIDPw("主", p.SSID, p.Password, p.Encryption, true); msg != "" {
		return msg
	}
	if p.GuestEnabled {
		if msg := validateSSIDPw("访客", p.GuestSSID, p.GuestPassword, p.GuestEncryption, true); msg != "" {
			return msg
		}
		if p.GuestEncryption == "" {
			p.GuestEncryption = "wpa2wpa3"
		}
	}
	if p.IoTEnabled {
		if msg := validateSSIDPw("IoT", p.IoTSSID, p.IoTPassword, p.IoTEncryption, true); msg != "" {
			return msg
		}
		if p.IoTEncryption == "" {
			p.IoTEncryption = "wpa2"
		}
		if p.IoTPairingWindow <= 0 {
			p.IoTPairingWindow = 15 // 配网模式默认 15 分钟自动关
		}
		if p.IoTPairingWindow > 1440 {
			return "IoT 配网窗口须为 1–1440 分钟"
		}
	}
	for _, bw := range []string{p.Bw24, p.Bw5} {
		switch bw {
		case "", "20", "40", "80", "160":
		default:
			return "频宽须为 20/40/80/160"
		}
	}
	return ""
}

// ---------- 终端列表（DHCP+ARP，备注持久化） ----------

func terminalList(s apCenterState) []map[string]any {
	arp := map[string]bool{}
	for _, line := range strings.Split(readFileTrim("/proc/net/arp"), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) >= 4 && f[3] != "00:00:00:00:00:00" {
			arp[strings.ToLower(f[3])] = true
		}
	}
	out := discoverLANDevices()
	for _, d := range out {
		mac := strings.ToLower(fmt.Sprint(d["mac"]))
		d["online"] = arp[mac]
		d["note"] = s.TerminalNotes[mac]
	}
	return out
}

// ---------- PoE / 温度 / 风扇状态 ----------

func poeTempStatus() map[string]any {
	temps := []map[string]any{}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	sort.Strings(zones)
	for _, z := range zones {
		raw := readFileTrim(filepath.Join(z, "temp"))
		if raw == "" {
			continue
		}
		milli, err := strconv.Atoi(raw)
		if err != nil {
			continue
		}
		temps = append(temps, map[string]any{
			"zone": filepath.Base(z), "type": readFileTrim(filepath.Join(z, "type")),
			"celsius": float64(milli) / 1000.0,
		})
	}
	fans := []map[string]any{}
	hwmons, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, h := range hwmons {
		name := readFileTrim(filepath.Join(h, "name"))
		inputs, _ := filepath.Glob(filepath.Join(h, "fan*_input"))
		for _, in := range inputs {
			fans = append(fans, map[string]any{"hwmon": name,
				"fan": filepath.Base(in), "rpm": readFileTrim(in)})
		}
		// hwmon 温度补充
		tinputs, _ := filepath.Glob(filepath.Join(h, "temp*_input"))
		for _, in := range tinputs {
			if milli, err := strconv.Atoi(readFileTrim(in)); err == nil && milli > 0 {
				temps = append(temps, map[string]any{"zone": name + "/" + filepath.Base(in),
					"type": "hwmon", "celsius": float64(milli) / 1000.0})
			}
		}
	}
	ports := []map[string]any{}
	ifaces, _ := filepath.Glob("/sys/class/net/*")
	sort.Strings(ifaces)
	for _, i := range ifaces {
		name := filepath.Base(i)
		if name == "lo" || strings.HasPrefix(name, "docker") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "hassio") {
			continue
		}
		ports = append(ports, map[string]any{"name": name,
			"carrier": readFileTrim(filepath.Join(i, "carrier")),
			"speed":   readFileTrim(filepath.Join(i, "speed"))})
	}
	return map[string]any{
		"temperatures": temps, "fans": fans, "ports": ports,
		"poeNote": "PoE 由 RTL8238B 硬件自治供电（疑似），每口功率/开关状态在真机验证前读不到，" +
			"此处只报网口 carrier/速率；温度/风扇读不到时为空，待真机确认传感器路径。",
		"hardwareVerified": false,
	}
}

// ---------- 网络诊断（自写） ----------

type diagItem struct {
	Name   string `json:"name"`
	Level  string `json:"level"` // ok|warn|fail|info
	Detail string `json:"detail"`
}

func pingOK(target string) bool {
	_, err := runCmd(4*time.Second, "ping", "-c", "1", "-W", "2", target)
	return err == nil
}

func runNetDiag() []diagItem {
	items := []diagItem{}
	add := func(name, level, detail string) {
		items = append(items, diagItem{name, level, detail})
	}
	// 默认路由 / 网关
	routeOut, _ := runCmd(5*time.Second, "ip", "route", "show", "default")
	gw := ""
	for _, f := range strings.Fields(routeOut) {
		if net.ParseIP(f) != nil && gw == "" && strings.Contains(routeOut, "via "+f) {
			gw = f
		}
	}
	if gw == "" {
		add("默认网关", "fail", "无默认路由（WAN 未拨号/未拿到 DHCP？）")
	} else if pingOK(gw) {
		add("默认网关", "ok", gw+" 可达")
	} else {
		add("默认网关", "warn", gw+" ping 不通（可能禁 ping）")
	}
	// 互联网连通（国内 DNS 服务器地址）
	if pingOK("223.5.5.5") {
		add("互联网", "ok", "223.5.5.5 可达")
	} else {
		add("互联网", "fail", "223.5.5.5 不可达，查 WAN/拨号/上行")
	}
	// DNS 解析
	if ips, err := net.LookupHost("www.baidu.com"); err == nil && len(ips) > 0 {
		add("DNS 解析", "ok", "www.baidu.com → "+ips[0])
	} else {
		add("DNS 解析", "fail", "解析失败: "+errStr(err))
	}
	// LAN / DHCP
	s := loadAPCenter()
	terms := terminalList(s)
	online := 0
	for _, t := range terms {
		if t["online"] == true {
			online++
		}
	}
	add("LAN 终端", "info", fmt.Sprintf("发现 %d 台（ARP 在线 %d 台），登记 AP %d 台，分组 %d 个",
		len(terms), online, len(s.APs), len(s.Groups)))
	// 地址冲突：同一 IP 多个 MAC / 同一 MAC 多个 IP
	byIP, byMAC := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, t := range terms {
		ip, mac := fmt.Sprint(t["ip"]), strings.ToLower(fmt.Sprint(t["mac"]))
		if byIP[ip] == nil {
			byIP[ip] = map[string]bool{}
		}
		byIP[ip][mac] = true
		if byMAC[mac] == nil {
			byMAC[mac] = map[string]bool{}
		}
		byMAC[mac][ip] = true
	}
	conflicts := []string{}
	for ip, macs := range byIP {
		if len(macs) > 1 {
			conflicts = append(conflicts, "IP "+ip+" 对应多个 MAC")
		}
	}
	for mac, ips := range byMAC {
		if len(ips) > 1 {
			conflicts = append(conflicts, "MAC "+mac+" 对应多个 IP")
		}
	}
	sort.Strings(conflicts)
	if len(conflicts) == 0 {
		add("地址冲突", "ok", "未发现 IP/MAC 冲突")
	} else {
		add("地址冲突", "warn", strings.Join(conflicts, "；"))
	}
	// WiFi：AC3 本机无无线（wifi 节点 disabled），无线靠外接 AP
	add("WiFi", "info", "AC3 本机无板载 WiFi，无线由外接 AP 提供；SSID/射频自动下发走官方 CSDP 专有协议，本面板只能导出模板手工填。")
	// HA 可达
	if c, err := net.DialTimeout("tcp", "127.0.0.1:8123", 2*time.Second); err == nil {
		c.Close()
		add("Home Assistant", "ok", "8123 可达")
	} else {
		add("Home Assistant", "warn", "8123 未就绪（启动中或 Supervisor 异常）")
	}
	return items
}

func handleNetDiag(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"items": runNetDiag(),
		"note": "自写诊断（ping/DNS/路由/租约/ARP），非官方 detect 子系统；结果仅供参考。"})
}

// ---------- 配网中心 v2 API ----------

func handleAPCenterV2Get(w http.ResponseWriter, r *http.Request) {
	s := loadAPCenter()
	groups := []map[string]any{}
	for _, g := range s.Groups {
		groups = append(groups, map[string]any{"name": g.Name, "note": g.Note,
			"profile": stripProfilePasswords(g.Profile),
			"passwordSet": g.Profile.Password != ""})
	}
	fw := s.Firmware
	if fw == nil {
		fw = []fwRecord{}
	}
	writeJSON(w, 200, map[string]any{
		"groups": groups, "terminals": terminalList(s), "firmware": fw,
		"poeTemp": poeTempStatus(), "boundary": apCenterBoundary,
	})
}

func handleAPCenterV2Post(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string      `json:"action"`
		Group    apGroup     `json:"group"`
		GroupOld string      `json:"groupOld"`
		APIP     string      `json:"apIp"`
		MAC      string      `json:"mac"`
		Note     string      `json:"note"`
		Firmware fwRecord    `json:"firmware"`
		Password string      `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	s := loadAPCenter()
	switch req.Action {
	case "save-group": // 新建/改名/改备注；Profile 留空 SSID 时保留原模板
		name := strings.TrimSpace(req.Group.Name)
		if name == "" || len(name) > 32 {
			writeJSON(w, 400, map[string]string{"error": "分组名须为 1–32 字符"})
			return
		}
		idx := -1
		for i, g := range s.Groups {
			if g.Name == req.GroupOld || (req.GroupOld == "" && g.Name == name) {
				idx = i
			}
		}
		prof := req.Group.Profile
		if idx >= 0 {
			old := s.Groups[idx].Profile
			if prof.SSID == "" {
				prof = old
			} else {
				if prof.Password == "" {
					prof.Password = old.Password
				}
				if prof.GuestPassword == "" {
					prof.GuestPassword = old.GuestPassword
				}
				if prof.IoTPassword == "" {
					prof.IoTPassword = old.IoTPassword
				}
			}
		}
		if prof.SSID != "" {
			if msg := validateWifiProfile(&prof); msg != "" {
				writeJSON(w, 400, map[string]string{"error": msg})
				return
			}
		}
		ng := apGroup{Name: name, Note: req.Group.Note, Profile: prof}
		if idx >= 0 {
			oldName := s.Groups[idx].Name
			s.Groups[idx] = ng
			if oldName != name { // AP 归组跟随改名
				for i := range s.APs {
					if s.APs[i].Group == oldName {
						s.APs[i].Group = name
					}
				}
			}
		} else {
			s.Groups = append(s.Groups, ng)
		}
	case "remove-group":
		kept := s.Groups[:0]
		for _, g := range s.Groups {
			if g.Name != req.Group.Name {
				kept = append(kept, g)
			}
		}
		s.Groups = kept
		for i := range s.APs { // 组内 AP 回默认分组
			if s.APs[i].Group == req.Group.Name {
				s.APs[i].Group = ""
			}
		}
	case "set-ap-group":
		found := false
		for i := range s.APs {
			if s.APs[i].IP == req.APIP {
				s.APs[i].Group = strings.TrimSpace(req.Group.Name)
				found = true
			}
		}
		if !found {
			writeJSON(w, 404, map[string]string{"error": "未登记的 AP IP"})
			return
		}
	case "terminal-note":
		mac := strings.ToLower(strings.TrimSpace(req.MAC))
		if mac == "" {
			writeJSON(w, 400, map[string]string{"error": "MAC 不能为空"})
			return
		}
		if s.TerminalNotes == nil {
			s.TerminalNotes = map[string]string{}
		}
		if strings.TrimSpace(req.Note) == "" {
			delete(s.TerminalNotes, mac)
		} else {
			s.TerminalNotes[mac] = req.Note
		}
	case "add-firmware": // 只登记不下发
		f := req.Firmware
		if strings.TrimSpace(f.Model) == "" || strings.TrimSpace(f.Version) == "" {
			writeJSON(w, 400, map[string]string{"error": "型号与版本必填"})
			return
		}
		if f.SHA256 != "" {
			if _, err := hex.DecodeString(f.SHA256); err != nil || len(f.SHA256) != 64 {
				writeJSON(w, 400, map[string]string{"error": "SHA256 须为 64 位十六进制"})
				return
			}
		}
		f.AddedAt = time.Now().Format("2006-01-02 15:04")
		s.Firmware = append(s.Firmware, f)
	case "remove-firmware":
		kept := s.Firmware[:0]
		for _, f := range s.Firmware {
			if !(f.Model == req.Firmware.Model && f.Version == req.Firmware.Version) {
				kept = append(kept, f)
			}
		}
		s.Firmware = kept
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

// 固件文件校验和登记辅助：对面板状态目录 firmware/ 下文件算 SHA256。
func firmwareFileSHA256(name string) (string, error) {
	if name != filepath.Base(name) || name == "" {
		return "", fmt.Errorf("文件名不合法")
	}
	b, err := os.ReadFile(filepath.Join(stateDir, "firmware", name))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
