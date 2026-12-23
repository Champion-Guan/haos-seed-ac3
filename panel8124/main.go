// SEED AC3 管理面板 (8124) — 自写实现，复刻冬瓜HAOS 8124 伴侣页的体验，
// 不含其任何代码/素材/品牌。单文件、仅标准库，静态交叉编译 aarch64。
//
// 鉴权：无烘焙默认口令。首次访问（仅限局域网私有地址）设置管理员密码，
// PBKDF2-SHA256 哈希存 /mnt/overlay/seed-ac3-panel/auth.json (0600)。
// 忘记密码：在 HA 终端/SSH 删除该文件后重启本服务即可重新设密。
package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	listenAddr   = ":8124"
	cookieName   = "panel_session"
	sessionTTL   = 12 * time.Hour
	pbkdf2Iter   = 210000
	maxUploadOTA = 2 << 30 // 2 GiB
)

var stateDir = envOr("PANEL_STATE_DIR", "/mnt/overlay/seed-ac3-panel")

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---------- auth ----------

type authFile struct {
	Salt string `json:"salt"`
	Hash string `json:"hash"`
	Iter int    `json:"iter"`
}

var (
	mu       sync.Mutex
	sessions = map[string]time.Time{}
	failures = map[string][]time.Time{}
)

func authPath() string { return filepath.Join(stateDir, "auth.json") }

func loadAuth() (*authFile, bool) {
	b, err := os.ReadFile(authPath())
	if err != nil {
		return nil, false
	}
	var a authFile
	if json.Unmarshal(b, &a) != nil || a.Hash == "" {
		return nil, false
	}
	return &a, true
}

func hashPassword(pw string, salt []byte, iter int) []byte {
	h, _ := pbkdf2.Key(sha256.New, pw, salt, iter, 32)
	return h
}

func savePassword(pw string) error {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	a := authFile{
		Salt: base64.StdEncoding.EncodeToString(salt),
		Hash: base64.StdEncoding.EncodeToString(hashPassword(pw, salt, pbkdf2Iter)),
		Iter: pbkdf2Iter,
	}
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		return err
	}
	b, _ := json.Marshal(a)
	tmp := authPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, authPath())
}

func checkPassword(pw string) bool {
	a, ok := loadAuth()
	if !ok {
		return false
	}
	salt, _ := base64.StdEncoding.DecodeString(a.Salt)
	want, _ := base64.StdEncoding.DecodeString(a.Hash)
	got := hashPassword(pw, salt, a.Iter)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func newSession(w http.ResponseWriter) {
	buf := make([]byte, 32)
	rand.Read(buf)
	tok := hex.EncodeToString(buf)
	mu.Lock()
	sessions[tok] = time.Now().Add(sessionTTL)
	mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		MaxAge: int(sessionTTL.Seconds()),
	})
}

func authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	mu.Lock()
	defer mu.Unlock()
	exp, ok := sessions[c.Value]
	if !ok || time.Now().After(exp) {
		delete(sessions, c.Value)
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isPrivateIP(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

func loginAllowed(ip string) bool {
	mu.Lock()
	defer mu.Unlock()
	cut := time.Now().Add(-5 * time.Minute)
	var keep []time.Time
	for _, t := range failures[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	failures[ip] = keep
	return len(keep) < 5
}

func loginFailed(ip string) {
	mu.Lock()
	failures[ip] = append(failures[ip], time.Now())
	mu.Unlock()
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	ctx := &cmdCtx{timeout: timeout}
	return ctx.run(name, args...)
}

type cmdCtx struct{ timeout time.Duration }

func (c *cmdCtx) run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	done := make(chan error, 1)
	var out []byte
	go func() {
		var err error
		out, err = cmd.CombinedOutput()
		done <- err
	}()
	select {
	case err := <-done:
		return string(out), err
	case <-time.After(c.timeout):
		cmd.Process.Kill()
		return string(out), fmt.Errorf("timeout")
	}
}

func readFileTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func humanBytes(n uint64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// ---------- status ----------

func cpuPercent() float64 {
	read := func() (idle, total uint64) {
		for _, line := range strings.Split(readFileTrim("/proc/stat"), "\n") {
			if strings.HasPrefix(line, "cpu ") {
				f := strings.Fields(line)[1:]
				for i, s := range f {
					v, _ := strconv.ParseUint(s, 10, 64)
					total += v
					if i == 3 || i == 4 {
						idle += v
					}
				}
				return
			}
		}
		return
	}
	i1, t1 := read()
	time.Sleep(300 * time.Millisecond)
	i2, t2 := read()
	if t2 == t1 {
		return 0
	}
	return 100 * (1 - float64(i2-i1)/float64(t2-t1))
}

func diskUsage(path string) map[string]any {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return nil
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	return map[string]any{
		"path": path, "total": humanBytes(total),
		"used": humanBytes(total - free), "free": humanBytes(free),
		"percent": pct(total-free, total),
	}
}

func pct(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) * 100 / float64(b)
}

func osRelease() map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(readFileTrim("/etc/os-release"), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = strings.Trim(v, `"`)
		}
	}
	return m
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	mem := map[string]uint64{}
	for _, line := range strings.Split(readFileTrim("/proc/meminfo"), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			v, _ := strconv.ParseUint(f[1], 10, 64)
			mem[strings.TrimSuffix(f[0], ":")] = v * 1024
		}
	}
	uptime, _ := strconv.ParseFloat(strings.Fields(readFileTrim("/proc/uptime") + " 0")[0], 64)
	temps := []map[string]any{}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		raw, err := strconv.ParseFloat(readFileTrim(filepath.Join(z, "temp")), 64)
		if err != nil {
			continue
		}
		temps = append(temps, map[string]any{
			"name": readFileTrim(filepath.Join(z, "type")),
			"c":    raw / 1000,
		})
	}
	rel := osRelease()
	haOK := false
	if resp, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://127.0.0.1:8123/"); err == nil {
		haOK = resp.StatusCode < 500
		resp.Body.Close()
	}
	writeJSON(w, 200, map[string]any{
		"hostname":    readFileTrim("/etc/hostname"),
		"os":          rel["PRETTY_NAME"],
		"version":     rel["VERSION_ID"],
		"variant":     rel["VARIANT"],
		"kernel":      readFileTrim("/proc/sys/kernel/osrelease"),
		"uptimeSec":   int64(uptime),
		"loadavg":     strings.Fields(readFileTrim("/proc/loadavg"))[:3],
		"cpuPercent":  cpuPercent(),
		"memTotal":    humanBytes(mem["MemTotal"]),
		"memUsed":     humanBytes(mem["MemTotal"] - mem["MemAvailable"]),
		"memPercent":  pct(mem["MemTotal"]-mem["MemAvailable"], mem["MemTotal"]),
		"temps":       temps,
		"disks":       []any{diskUsage("/mnt/data"), diskUsage("/mnt/overlay"), diskUsage("/")},
		"haReachable": haOK,
		"time":        time.Now().Format("2006-01-02 15:04:05"),
	})
}

// ---------- network ----------

func handleNetwork(w http.ResponseWriter, r *http.Request) {
	counters := map[string][2]uint64{}
	for _, line := range strings.Split(readFileTrim("/proc/net/dev"), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) >= 9 {
			rx, _ := strconv.ParseUint(f[0], 10, 64)
			tx, _ := strconv.ParseUint(f[8], 10, 64)
			counters[strings.TrimSpace(name)] = [2]uint64{rx, tx}
		}
	}
	ifaces, _ := net.Interfaces()
	list := []map[string]any{}
	for _, ifc := range ifaces {
		if ifc.Name == "lo" {
			continue
		}
		addrs, _ := ifc.Addrs()
		var ips []string
		for _, a := range addrs {
			ips = append(ips, a.String())
		}
		c := counters[ifc.Name]
		list = append(list, map[string]any{
			"name":  ifc.Name,
			"mac":   ifc.HardwareAddr.String(),
			"state": readFileTrim("/sys/class/net/" + ifc.Name + "/operstate"),
			"speed": readFileTrim("/sys/class/net/" + ifc.Name + "/speed"),
			"ips":   ips,
			"rx":    humanBytes(c[0]),
			"tx":    humanBytes(c[1]),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["name"].(string) < list[j]["name"].(string) })

	leases := []map[string]string{}
	for _, p := range []string{"/var/lib/misc/dnsmasq.leases", "/var/lib/dnsmasq/dnsmasq.leases", "/run/dnsmasq.leases"} {
		for _, line := range strings.Split(readFileTrim(p), "\n") {
			f := strings.Fields(line)
			if len(f) >= 4 {
				leases = append(leases, map[string]string{
					"expiry": f[0], "mac": f[1], "ip": f[2], "name": f[3],
				})
			}
		}
		if len(leases) > 0 {
			break
		}
	}
	gw := ""
	for _, line := range strings.Split(readFileTrim("/proc/net/route"), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) >= 3 && f[1] == "00000000" {
			b, _ := hex.DecodeString(f[2])
			if len(b) == 4 {
				gw = fmt.Sprintf("%d.%d.%d.%d via %s", b[3], b[2], b[1], b[0], f[0])
			}
		}
	}
	writeJSON(w, 200, map[string]any{
		"interfaces": list, "leases": leases, "gateway": gw,
		"dns": readFileTrim("/etc/resolv.conf"),
	})
}

// ---------- docker / supervisor ----------

func handleDocker(w http.ResponseWriter, r *http.Request) {
	out, err := runCmd(15*time.Second, dockerBin, "ps", "-a", "--format", "{{json .}}")
	containers := []json.RawMessage{}
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if line != "" {
				containers = append(containers, json.RawMessage(line))
			}
		}
	}
	ver, _ := runCmd(10*time.Second, dockerBin, "version", "--format", "{{.Server.Version}}")
	supState, _ := runCmd(10*time.Second, "systemctl", "is-active", "haos-supervisor.service")
	writeJSON(w, 200, map[string]any{
		"dockerVersion":  strings.TrimSpace(ver),
		"supervisorUnit": strings.TrimSpace(supState),
		"containers":     containers,
		"error":          errStr(err),
	})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ---------- logs ----------

var logUnits = map[string]string{
	"all": "", "panel": "seed-ac3-panel.service",
	"supervisor": "haos-supervisor.service", "docker": "docker.service",
	"network": "NetworkManager.service", "dnsmasq": "dnsmasq.service",
	"router": "seed-ac3-router.service", "rauc": "rauc.service",
	"definst": "seed-ac3-definst.service", "markers": "seed-ac3-markers.service",
	"autoscan": "seed-ac3-autoscan.service", "bootcheck": "seed-ac3-bootcheck.service",
	"ttyd":         "seed-ac3-ttyd.service",
	"routerconfig": "seed-ac3-router-config.service", "port80": "seed-ac3-port80.service",
	"doh": "seed-ac3-doh.service", "proxy": "seed-ac3-proxy.service", "bluetooth": "bluetooth.service",
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	unit := logUnits[r.URL.Query().Get("unit")]
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 || lines > 1000 {
		lines = 200
	}
	args := []string{"--no-pager", "-o", "short-iso", "-n", strconv.Itoa(lines)}
	if unit != "" {
		args = append(args, "-u", unit)
	}
	out, err := runCmd(20*time.Second, "journalctl", args...)
	writeJSON(w, 200, map[string]any{"log": out, "error": errStr(err)})
}

// ---------- mirrors ----------

type mirrorConfig struct {
	Profile       string   `json:"profile"` // cn | official | custom
	DockerMirrors []string `json:"dockerMirrors"`
	GHCR          string   `json:"ghcr"`
	Quay          string   `json:"quay"`
	GCR           string   `json:"gcr"`
}

// 预置方案：2026-12-23 本机 curl 实测可用（manifest+blob HEAD 200；
// 本机出口在境外，国内速度未验，AC3 上需复测）。第三方镜像站可能
// 随时失效/转收费，故多源备份且可在面板切换回官方源。
// GHCR/Quay/GCR 字段可逗号分隔多个镜像，按序写入 hosts.toml。
var mirrorPresets = map[string]mirrorConfig{
	"official": {Profile: "official"},
	"cn": {
		Profile: "cn",
		DockerMirrors: []string{
			"https://dockerproxy.net",
			"https://docker.m.daocloud.io",
			"https://docker.1ms.run",
		},
		GHCR: "https://ghcr.nju.edu.cn,https://ghcr.dockerproxy.net",
		Quay: "https://quay.nju.edu.cn,https://quay.m.daocloud.io",
		GCR:  "https://gcr.nju.edu.cn,https://gcr.m.daocloud.io",
	},
}

func mirrorPath() string { return filepath.Join(stateDir, "mirrors.json") }

func loadMirrors() mirrorConfig {
	b, err := os.ReadFile(mirrorPath())
	if err == nil {
		var m mirrorConfig
		if json.Unmarshal(b, &m) == nil {
			return m
		}
	}
	// 面板未手动设置过时，默认由 boot 标记 mirrors 决定
	// （标记缺失/损坏回退 official 安全默认；出厂标记为 cn）
	if loadMarkers().Mirrors == "cn" {
		return mirrorPresets["cn"]
	}
	return mirrorPresets["official"]
}

// 生成 docker daemon.json 与 containerd hosts.toml 到 stateDir/generated/，
// 由 apply-mirrors.sh bind-mount 到 /etc 下（rootfs 只读）。
func generateMirrorFiles(m mirrorConfig) error {
	gen := filepath.Join(stateDir, "generated")
	if err := os.MkdirAll(gen, 0755); err != nil {
		return err
	}
	daemon := map[string]any{
		"log-driver": "journald",
		"log-opts":   map[string]string{"tag": "{{.Name}}"},
		"data-root":  "/mnt/data/docker",
		"bip":        "172.30.232.1/23",
		"ipv6":       true,
	}
	if len(m.DockerMirrors) > 0 {
		daemon["registry-mirrors"] = m.DockerMirrors
	}
	b, _ := json.MarshalIndent(daemon, "", "    ")
	if err := os.WriteFile(filepath.Join(gen, "docker-daemon.json"), b, 0644); err != nil {
		return err
	}
	for reg, mirror := range map[string]string{
		"ghcr.io": m.GHCR, "quay.io": m.Quay, "gcr.io": m.GCR,
	} {
		dir := filepath.Join(gen, "certs.d", reg)
		os.MkdirAll(dir, 0755)
		content := fmt.Sprintf("server = \"https://%s\"\n", reg)
		for _, m := range strings.Split(mirror, ",") {
			if m = strings.TrimSpace(m); m != "" {
				content += fmt.Sprintf("\n[host.\"%s\"]\n  capabilities = [\"pull\", \"resolve\"]\n", m)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "hosts.toml"), []byte(content), 0644); err != nil {
			return err
		}
	}
	return nil
}

func handleMirrorsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"current": loadMirrors(), "presets": mirrorPresets,
	})
}

func handleMirrorsPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		mirrorConfig
		Apply    string `json:"apply"` // now | later
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	m := req.mirrorConfig
	if p, ok := mirrorPresets[m.Profile]; ok && m.Profile != "custom" {
		m = p
	}
	// 基本校验：只接受 https URL
	urls := append([]string{}, m.DockerMirrors...)
	for _, f := range []string{m.GHCR, m.Quay, m.GCR} {
		urls = append(urls, strings.Split(f, ",")...)
	}
	for _, u := range urls {
		if u = strings.TrimSpace(u); u != "" && !strings.HasPrefix(u, "https://") {
			writeJSON(w, 400, map[string]string{"error": "镜像地址必须以 https:// 开头: " + u})
			return
		}
	}
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(mirrorPath(), b, 0600); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := generateMirrorFiles(m); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	msg := "已保存，下次重启生效"
	if req.Apply == "now" {
		out, err := runCmd(120*time.Second, "/usr/lib/seed-ac3/apply-mirrors.sh", "--restart")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "应用失败: " + err.Error(), "log": out})
			return
		}
		msg = "已保存并立即应用（Docker/Supervisor 已重启，HA 短暂中断后恢复）"
	}
	writeJSON(w, 200, map[string]string{"message": msg})
}

// ---------- actions / OTA ----------

func handleAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string `json:"action"`
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	var args []string
	switch req.Action {
	case "reboot":
		args = []string{"reboot"}
	case "shutdown":
		args = []string{"poweroff"}
	case "restart-supervisor":
		out, err := runCmd(60*time.Second, "systemctl", "restart", "haos-supervisor.service")
		writeJSON(w, 200, map[string]string{"message": "Supervisor 重启已触发", "log": out, "error": errStr(err)})
		return
	default:
		writeJSON(w, 400, map[string]string{"error": "未知操作"})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "正在执行，页面将断开连接"})
	go func() {
		time.Sleep(time.Second)
		exec.Command("systemctl", args...).Run()
	}()
}

func uploadDir() string {
	d := "/mnt/data/seed-ac3-panel-upload"
	os.MkdirAll(d, 0700)
	return d
}

func handleOTAUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadOTA)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "上传解析失败: " + err.Error()})
		return
	}
	if !checkPassword(r.FormValue("password")) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	f, hdr, err := r.FormFile("bundle")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "未收到文件"})
		return
	}
	defer f.Close()
	name := filepath.Base(hdr.Filename)
	if !strings.HasSuffix(name, ".raucb") {
		writeJSON(w, 400, map[string]string{"error": "只接受 .raucb 升级包"})
		return
	}
	dst := filepath.Join(uploadDir(), name)
	out, err := os.Create(dst)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	n, err := io.Copy(out, f)
	out.Close()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	info, ierr := runCmd(60*time.Second, "rauc", "info", dst)
	writeJSON(w, 200, map[string]any{
		"file": name, "size": humanBytes(uint64(n)),
		"info": info, "infoError": errStr(ierr),
	})
}

func handleOTAInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File     string `json:"file"`
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	path := filepath.Join(uploadDir(), filepath.Base(req.File))
	if _, err := os.Stat(path); err != nil {
		writeJSON(w, 400, map[string]string{"error": "升级包不存在，请先上传"})
		return
	}
	out, err := runCmd(15*time.Minute, "rauc", "install", path)
	writeJSON(w, 200, map[string]any{
		"log": out, "error": errStr(err),
		"message": map[bool]string{true: "安装完成，重启后切换到新系统", false: "安装失败，当前系统未受影响"}[err == nil],
	})
}

// ---------- auth handlers ----------

func handleSetup(w http.ResponseWriter, r *http.Request) {
	if _, ok := loadAuth(); ok {
		writeJSON(w, 400, map[string]string{"error": "已设置过密码"})
		return
	}
	if !isPrivateIP(clientIP(r)) {
		writeJSON(w, 403, map[string]string{"error": "首次设密仅限局域网访问"})
		return
	}
	var req struct{ Password, Confirm string }
	if readJSON(r, &req) != nil || len(req.Password) < 8 {
		writeJSON(w, 400, map[string]string{"error": "密码至少 8 位"})
		return
	}
	if req.Password != req.Confirm {
		writeJSON(w, 400, map[string]string{"error": "两次输入不一致"})
		return
	}
	if err := savePassword(req.Password); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	newSession(w)
	writeJSON(w, 200, map[string]string{"message": "密码已设置"})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !loginAllowed(ip) {
		writeJSON(w, 429, map[string]string{"error": "尝试次数过多，请 5 分钟后再试"})
		return
	}
	var req struct{ Password string }
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		loginFailed(ip)
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	newSession(w)
	writeJSON(w, 200, map[string]string{"message": "登录成功"})
}

func handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	var req struct{ Old, New, Confirm string }
	if readJSON(r, &req) != nil || !checkPassword(req.Old) {
		writeJSON(w, 403, map[string]string{"error": "原密码不正确"})
		return
	}
	if len(req.New) < 8 || req.New != req.Confirm {
		writeJSON(w, 400, map[string]string{"error": "新密码至少 8 位且两次一致"})
		return
	}
	if err := savePassword(req.New); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "密码已修改"})
}

func requireAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			writeJSON(w, 401, map[string]string{"error": "未登录"})
			return
		}
		h(w, r)
	}
}

// ---------- boot 标记 / 首启自动装 API ----------

func handleMarkersGet(w http.ResponseWriter, r *http.Request) {
	catalog := []definstItem{}
	for _, id := range definstOrder {
		catalog = append(catalog, definstCatalog[id])
	}
	repoCatalog := []addonRepo{}
	for _, id := range addonRepoOrder {
		repoCatalog = append(repoCatalog, addonRepoCatalog[id])
	}
	writeJSON(w, 200, map[string]any{
		"markers": loadMarkers(), "path": markerPath(),
		"catalog": catalog, "repoCatalog": repoCatalog, "definst": loadDefinstState(),
	})
}

func handleMarkersPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		markers
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	m := req.markers
	// 白名单校验（与 loadMarkers 同一套规则）
	if m.Zone != "cn" && m.Zone != "global" ||
		m.Mirrors != "cn" && m.Mirrors != "official" ||
		m.Definst != "on" && m.Definst != "off" ||
		m.Autoscan != "on" && m.Autoscan != "off" ||
		m.Port80 != "off" && m.Port80 != "panel" && m.Port80 != "ha" ||
		m.RouterConfig != "panel" && m.RouterConfig != "factory" ||
		m.Lang != "zh-CN" && m.Lang != "en" {
		writeJSON(w, 400, map[string]string{"error": "标记取值非法"})
		return
	}
	for _, id := range m.DefinstItems {
		if _, ok := definstCatalog[id]; !ok {
			writeJSON(w, 400, map[string]string{"error": "未知自动装项: " + id})
			return
		}
	}
	for _, id := range m.AddonRepos {
		if _, ok := addonRepoCatalog[id]; !ok {
			writeJSON(w, 400, map[string]string{"error": "未知加载项仓库: " + id})
			return
		}
	}
	if m.GithubProxy != "" && !strings.HasPrefix(m.GithubProxy, "https://") {
		writeJSON(w, 400, map[string]string{"error": "github_proxy 必须以 https:// 开头"})
		return
	}
	m.GithubProxy = strings.TrimSuffix(m.GithubProxy, "/")
	if err := saveMarkers(m); err != nil {
		writeJSON(w, 500, map[string]string{"error": "写 boot 分区失败: " + err.Error()})
		return
	}
	runBootMarkers()
	writeJSON(w, 200, map[string]string{"message": "标记已写入 boot 分区，重启后生效（镜像源若已在面板手动设置过，以面板设置为准）"})
}

func handleDefinstPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string `json:"action"` // retry | reset
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	switch req.Action {
	case "retry":
		go runFirstbootInstall(true)
		writeJSON(w, 200, map[string]string{"message": "已开始重试自动装，状态稍后刷新查看"})
	case "reset":
		os.Remove(definstStatePath())
		writeJSON(w, 200, map[string]string{"message": "自动装状态已重置，下次开机将按标记重新执行"})
	default:
		writeJSON(w, 400, map[string]string{"error": "未知操作"})
	}
}

func main() {
	os.MkdirAll(stateDir, 0700)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "gen-mirrors":
			// apply-mirrors.sh 在 docker 启动前调用：只生成配置后退出
			if err := generateMirrorFiles(loadMirrors()); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "boot-markers":
			runBootMarkers()
			return
		case "mirror-scan":
			runMirrorScanBoot()
			return
		case "boot-check":
			runBootCheckCmd()
			return
		case "firstboot-install":
			runFirstbootInstall(len(os.Args) > 2 && os.Args[2] == "--force")
			return
		case "apply-router-config":
			if err := applyRouterConfig(); err != nil {
				fmt.Fprintln(os.Stderr, "seed-ac3 router-config:", err)
				os.Exit(1)
			}
			return
		case "doh-proxy":
			runDoHProxy()
			return
		case "apply-proxy":
			runApplyProxy()
			return
		case "cli":
			os.Exit(runCLI(os.Args[2:]))
		case "port80-proxy":
			force := ""
			if len(os.Args) > 2 {
				force = os.Args[2]
			}
			runPort80Proxy(force)
			return
		}
	}
	// 首启生成默认镜像配置（bind-mount 由 seed-ac3-mirrors.service 在
	// docker 启动前完成；这里保证 generated/ 始终与 mirrors.json 一致）
	generateMirrorFiles(loadMirrors())

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, indexHTML)
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		_, hasAuth := loadAuth()
		writeJSON(w, 200, map[string]any{
			"needSetup": !hasAuth, "authed": authed(r),
			"lanOnly": isPrivateIP(clientIP(r)),
		})
	})
	mux.HandleFunc("/api/setup", handleSetup)
	mux.HandleFunc("/api/login", handleLogin)
	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			mu.Lock()
			delete(sessions, c.Value)
			mu.Unlock()
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1})
		writeJSON(w, 200, map[string]string{"message": "已退出"})
	})
	mux.HandleFunc("/api/status", requireAuth(handleStatus))
	mux.HandleFunc("/api/network", requireAuth(handleNetwork))
	mux.HandleFunc("/api/router", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleRouterPost(w, r)
		} else {
			handleRouterGet(w, r)
		}
	}))
	mux.HandleFunc("/api/router/rollback", requireAuth(handleRouterRollback))
	mux.HandleFunc("/api/docker", requireAuth(handleDocker))
	mux.HandleFunc("/api/container", requireAuth(handleContainerAction))
	mux.HandleFunc("/api/addons", requireAuth(handleAddonsGet))
	mux.HandleFunc("/api/addons/update", requireAuth(handleAddonUpdate))
	mux.HandleFunc("/api/bluetooth", requireAuth(handleBluetooth))
	mux.HandleFunc("/api/doh", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleDoHPost(w, r)
		} else {
			handleDoHGet(w, r)
		}
	}))
	mux.HandleFunc("/api/proxy", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleProxyPost(w, r)
		} else {
			handleProxyGet(w, r)
		}
	}))
	mux.HandleFunc("/api/apcenter", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleAPCenterPost(w, r)
		} else {
			handleAPCenterGet(w, r)
		}
	}))
	mux.HandleFunc("/api/apcenter/export", requireAuth(handleAPCenterExport))
	mux.HandleFunc("/api/apcenter/v2", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleAPCenterV2Post(w, r)
		} else {
			handleAPCenterV2Get(w, r)
		}
	}))
	mux.HandleFunc("/api/netdiag", requireAuth(handleNetDiag))
	mux.HandleFunc("/api/logs", requireAuth(handleLogs))
	mux.HandleFunc("/api/mirrors", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleMirrorsPost(w, r)
		} else {
			handleMirrorsGet(w, r)
		}
	}))
	mux.HandleFunc("/api/action", requireAuth(handleAction))
	mux.HandleFunc("/api/password", requireAuth(handlePasswordChange))
	mux.HandleFunc("/api/markers", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleMarkersPost(w, r)
		} else {
			handleMarkersGet(w, r)
		}
	}))
	mux.HandleFunc("/api/definst", requireAuth(handleDefinstPost))
	mux.HandleFunc("/api/ota/upload", requireAuth(handleOTAUpload))
	mux.HandleFunc("/api/ota/install", requireAuth(handleOTAInstall))
	mux.HandleFunc("/api/ota/check", requireAuth(handleOTACheck))
	mux.HandleFunc("/api/ota/download", requireAuth(handleOTADownload))
	mux.HandleFunc("/api/ha/versions", requireAuth(handleHAVersions))
	mux.HandleFunc("/api/ha/job", requireAuth(handleHAJob))
	mux.HandleFunc("/api/ha/core-update", requireAuth(handleHACoreUpdate))
	mux.HandleFunc("/api/ha/supervisor-update", requireAuth(handleHASupervisorUpdate))
	mux.HandleFunc("/api/ha/rollback", requireAuth(handleHARollback))
	mux.HandleFunc("/api/ha/backups", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleHABackupCreate(w, r)
		} else {
			handleHABackupsGet(w, r)
		}
	}))
	mux.HandleFunc("/api/ha/backups/download", requireAuth(handleHABackupDownload))
	mux.HandleFunc("/api/ha/backups/delete", requireAuth(handleHABackupDelete))
	mux.HandleFunc("/api/ha/backups/restore", requireAuth(handleHABackupRestore))
	mux.HandleFunc("/api/mirrors/scan", requireAuth(handleMirrorScan))
	mux.HandleFunc("/api/bootcheck", requireAuth(handleBootCheck))
	mux.HandleFunc("/api/ttyd", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleTTYDPost(w, r)
		} else {
			handleTTYDGet(w, r)
		}
	}))

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	fmt.Println("seed-ac3 panel listening on", listenAddr, "state:", stateDir)
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
