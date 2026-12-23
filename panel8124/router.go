// 路由配置（dev4）：LAN 网段/DHCP/PPPoE/DNS 上游在 8124 面板可改，
// 配置持久化到 overlay 分区，重启生效。自写实现。
//
// 持久化与开机应用机制（核查 HAOS 既有 bind 后选定）：
//   - 配置本体：/mnt/overlay/seed-ac3-panel/router.json（0600，含
//     PPPoE 密码），上一份备份 router.json.prev 可回滚。
//   - NM keyfile：HAOS 自带 etc-NetworkManager-system\x2dconnections.mount
//     把 /mnt/overlay/etc/NetworkManager/system-connections bind 到
//     /etc/NetworkManager/system-connections，且 haos-overlay 只建空
//     目录、不拷贝 rootfs 里的板级 keyfile——所以开机时由
//     seed-ac3-router-config.service（NM 启动前）运行本文件子命令
//     apply-router-config，把生成的 br-lan/lan*-slave/wan-* keyfile
//     直接写进该 bind 源目录（0600），不另加 bind、不与 HAOS 冲突；
//     这同时补上了首启种子（否则空 overlay 会遮住 rootfs keyfile）。
//     只覆盖我们托管的连接 id，用户/haos-config 放的其他文件不动。
//   - dnsmasq/nftables 配置在只读 rootfs：与镜像源同一做法，生成文件
//     放 stateDir/generated/router/，开机 bind-mount 覆盖
//     /etc/dnsmasq.d/seed-ac3-lan.conf 与 /etc/nftables/router.nft，
//     保证改网段/切 PPPoE 时 NM、DHCP、NAT 三处口径一致。
//
// 防失联：保存只落盘、重启生效，保存前备份上一份；面板可恢复上一份
// 或出厂配置（192.168.50.1/24）。彻底失联时：删 overlay 上的
// router.json（HA 终端/SSH/ttyd 里 rm 后重启），或把 boot 标记
// router_config 改为 factory 后重启，均回出厂网段。
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type routerConfig struct {
	LanIP         string   `json:"lanIP"`         // 网关 IP，如 192.168.50.1
	PrefixLen     int      `json:"prefixLen"`     // 掩码前缀，如 24
	DHCPStart     string   `json:"dhcpStart"`     // DHCP 池起始
	DHCPEnd       string   `json:"dhcpEnd"`       // DHCP 池结束
	LeaseHours    int      `json:"leaseHours"`    // 租期（小时）
	WANMode       string   `json:"wanMode"`       // dhcp | pppoe（二选一）
	PPPoEUser     string   `json:"pppoeUser"`     // PPPoE 账号
	PPPoEPassword string   `json:"pppoePassword"` // PPPoE 密码（仅落盘，API 不回显）
	DNSUpstream   []string `json:"dnsUpstream"`   // dnsmasq 上游 DNS
	UpdatedAt     string   `json:"updatedAt,omitempty"`
}

// 出厂默认 = dev0 起的占位网段，DNS 上游定版阿里+腾讯公共 DNS。
var factoryRouterConfig = routerConfig{
	LanIP: "192.168.50.1", PrefixLen: 24,
	DHCPStart: "192.168.50.100", DHCPEnd: "192.168.50.200", LeaseHours: 12,
	WANMode: "dhcp", DNSUpstream: []string{"223.5.5.5", "119.29.29.29"},
}

func routerConfigPath() string     { return filepath.Join(stateDir, "router.json") }
func routerConfigPrevPath() string { return filepath.Join(stateDir, "router.json.prev") }
func routerGenDir() string         { return filepath.Join(stateDir, "generated", "router") }

// NM keyfile 持久化目录 = HAOS bind 源（见文件头说明）。
var nmConnDir = envOr("PANEL_NM_DIR", "/mnt/overlay/etc/NetworkManager/system-connections")

// ---------- 校验 ----------

func parseIPv4(s string) (uint32, bool) {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return 0, false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return 0, false
	}
	return uint32(ip4[0])<<24 | uint32(ip4[1])<<16 | uint32(ip4[2])<<8 | uint32(ip4[3]), true
}

func ipv4String(v uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", v>>24, v>>16&0xff, v>>8&0xff, v&0xff)
}

func isPrivateIPv4(v uint32) bool {
	switch {
	case v>>24 == 10:
		return true
	case v>>24 == 172 && v>>16&0xf0 == 16:
		return true
	case v>>16 == 0xc0a8:
		return true
	}
	return false
}

// validateRouterConfig 严格校验，非法返回中文错误，调用方拒绝落盘。
func validateRouterConfig(c routerConfig) error {
	lan, ok := parseIPv4(c.LanIP)
	if !ok {
		return fmt.Errorf("网关 IP 不是合法 IPv4 地址: %s", c.LanIP)
	}
	if !isPrivateIPv4(lan) {
		return fmt.Errorf("网关 IP 必须是私有地址（10/172.16-31/192.168 网段）: %s", c.LanIP)
	}
	if c.PrefixLen < 16 || c.PrefixLen > 30 {
		return fmt.Errorf("掩码前缀须在 /16–/30 之间: /%d", c.PrefixLen)
	}
	mask := ^uint32(0) << (32 - c.PrefixLen)
	network, broadcast := lan&mask, lan|^mask
	if lan == network || lan == broadcast {
		return fmt.Errorf("网关 IP 不能是网段的网络地址或广播地址: %s/%d", c.LanIP, c.PrefixLen)
	}
	start, ok1 := parseIPv4(c.DHCPStart)
	end, ok2 := parseIPv4(c.DHCPEnd)
	if !ok1 || !ok2 {
		return fmt.Errorf("DHCP 范围不是合法 IPv4 地址: %s – %s", c.DHCPStart, c.DHCPEnd)
	}
	if start > end {
		return fmt.Errorf("DHCP 起始地址大于结束地址: %s > %s", c.DHCPStart, c.DHCPEnd)
	}
	for _, v := range []uint32{start, end} {
		if v&mask != network {
			return fmt.Errorf("DHCP 地址 %s 不在 LAN 网段 %s/%d 内", ipv4String(v), ipv4String(network), c.PrefixLen)
		}
		if v == network || v == broadcast {
			return fmt.Errorf("DHCP 地址不能是网络/广播地址: %s", ipv4String(v))
		}
		if v == lan {
			return fmt.Errorf("DHCP 范围不能包含网关 IP %s", c.LanIP)
		}
	}
	if start <= lan && lan <= end {
		return fmt.Errorf("DHCP 范围不能包含网关 IP %s", c.LanIP)
	}
	if c.LeaseHours < 1 || c.LeaseHours > 720 {
		return fmt.Errorf("DHCP 租期须在 1–720 小时之间: %d", c.LeaseHours)
	}
	if c.WANMode != "dhcp" && c.WANMode != "pppoe" {
		return fmt.Errorf("WAN 模式必须是 dhcp 或 pppoe: %s", c.WANMode)
	}
	if strings.TrimSpace(c.PPPoEUser) != c.PPPoEUser || strings.ContainsAny(c.PPPoEUser+c.PPPoEPassword, "\r\n\x00") {
		return fmt.Errorf("PPPoE 账号/密码不能含换行或首尾空格")
	}
	if c.WANMode == "pppoe" {
		if c.PPPoEUser == "" {
			return fmt.Errorf("PPPoE 模式下账号不能为空")
		}
		if c.PPPoEPassword == "" {
			return fmt.Errorf("PPPoE 模式下密码不能为空")
		}
	}
	if len(c.DNSUpstream) == 0 || len(c.DNSUpstream) > 4 {
		return fmt.Errorf("DNS 上游须填 1–4 个")
	}
	seen := map[string]bool{}
	for _, d := range c.DNSUpstream {
		v, ok := parseIPv4(d)
		if !ok {
			return fmt.Errorf("DNS 上游不是合法 IPv4 地址: %s", d)
		}
		if v == lan {
			return fmt.Errorf("DNS 上游不能是网关自身（会形成解析环）: %s", d)
		}
		if seen[d] {
			return fmt.Errorf("DNS 上游重复: %s", d)
		}
		seen[d] = true
	}
	return nil
}

func (c routerConfig) networkCIDR() string {
	lan, _ := parseIPv4(c.LanIP)
	mask := ^uint32(0) << (32 - c.PrefixLen)
	return fmt.Sprintf("%s/%d", ipv4String(lan&mask), c.PrefixLen)
}

func (c routerConfig) netmask() string {
	return ipv4String(^uint32(0) << (32 - c.PrefixLen))
}

// ---------- 落盘 / 读取 ----------

func writeRouterConfigFile(path string, c routerConfig) error {
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readRouterConfigFile(path string) (routerConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return routerConfig{}, err
	}
	var c routerConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return routerConfig{}, err
	}
	if err := validateRouterConfig(c); err != nil {
		return routerConfig{}, err
	}
	return c, nil
}

// storedRouterConfig 面板里保存的配置（文件缺失/损坏时回出厂）。
func storedRouterConfig() (routerConfig, string) {
	if c, err := readRouterConfigFile(routerConfigPath()); err == nil {
		return c, "file"
	}
	return factoryRouterConfig, "factory"
}

// effectiveRouterConfig 开机真正生效的配置：boot 标记
// router_config=factory 时强制出厂（防失联通道）；router.json
// 损坏时依次回退上一份、出厂，绝不因配置问题起不来。
func effectiveRouterConfig() (routerConfig, string) {
	if loadMarkers().RouterConfig == "factory" {
		return factoryRouterConfig, "factory-marker"
	}
	if c, err := readRouterConfigFile(routerConfigPath()); err == nil {
		return c, "file"
	} else if !os.IsNotExist(err) {
		fmt.Println("seed-ac3 router-config: router.json 不可用，尝试上一份:", err)
	}
	if c, err := readRouterConfigFile(routerConfigPrevPath()); err == nil {
		return c, "prev"
	}
	return factoryRouterConfig, "factory"
}

// ---------- 生成 NM keyfile / dnsmasq / nftables ----------

const genHeader = "# 由 8124 面板按路由配置生成，勿手改（在面板「网络与路由」页修改，重启生效）。\n"

func renderBrLan(c routerConfig) string {
	return genHeader + fmt.Sprintf(`[connection]
id=br-lan
type=bridge
interface-name=br-lan
autoconnect=true
autoconnect-priority=20

[bridge]
stp=false

[ipv4]
method=manual
address1=%s/%d

[ipv6]
method=link-local

[proxy]
`, c.LanIP, c.PrefixLen)
}

func renderLanSlave(n int) string {
	return genHeader + fmt.Sprintf(`[connection]
id=lan%d-slave
type=ethernet
interface-name=lan%d
autoconnect=true
master=br-lan
slave-type=bridge

[ethernet]

[bridge-port]
`, n, n)
}

func renderWanDHCP(c routerConfig) string {
	return genHeader + fmt.Sprintf(`[connection]
id=wan-dhcp
type=ethernet
interface-name=eth0
autoconnect=%t
autoconnect-priority=10

[ethernet]

[ipv4]
method=auto
ignore-auto-dns=false

[ipv6]
method=auto
addr-gen-mode=default

[proxy]
`, c.WANMode == "dhcp")
}

func renderWanPPPoE(c routerConfig) string {
	user, pass := c.PPPoEUser, c.PPPoEPassword
	if user == "" {
		user = "__PPPOE_USERNAME__"
	}
	if pass == "" {
		pass = "__PPPOE_PASSWORD__"
	}
	return genHeader + fmt.Sprintf(`[connection]
id=wan-pppoe
type=pppoe
interface-name=eth0
autoconnect=%t
autoconnect-priority=10

[pppoe]
username=%s
password=%s

[ethernet]
mtu=1492

[ipv4]
method=auto
ignore-auto-dns=false

[ipv6]
method=auto
addr-gen-mode=default

[proxy]
`, c.WANMode == "pppoe", user, pass)
}

func renderDnsmasq(c routerConfig) string {
	var b strings.Builder
	b.WriteString(genHeader)
	b.WriteString(`# DHCP + DNS 只服务 LAN 桥，永不在 WAN 回答。
interface=br-lan
bind-dynamic
except-interface=eth0
except-interface=ppp0

`)
	fmt.Fprintf(&b, "dhcp-range=%s,%s,%s,%dh\n", c.DHCPStart, c.DHCPEnd, c.netmask(), c.LeaseHours)
	fmt.Fprintf(&b, "dhcp-option=option:router,%s\n", c.LanIP)
	fmt.Fprintf(&b, "dhcp-option=option:dns-server,%s\n", c.LanIP)
	b.WriteString(`
domain=lan
expand-hosts
local=/lan/

# 不读 /etc/resolv.conf（NM 改写，有环路风险），上游面板可改。
no-resolv
`)
	if doh := loadDoH(); doh.Enabled {
		// dev5 DoH 开：上游指向本机 DoH 转发器（失败自动回退普通上游，
		// 见 dev5.go）；关则走下面普通上游，可随时回退。
		b.WriteString("# DoH 已开启（" + doh.Provider + "）：经本机转发器加密查询\nserver=127.0.0.1#5353\n")
	} else {
		for _, d := range c.DNSUpstream {
			fmt.Fprintf(&b, "server=%s\n", d)
		}
	}
	b.WriteString(`
bogus-priv
domain-needed
dhcp-authoritative
`)
	return b.String()
}

// renderNft 与 rootfs-overlay/etc/nftables/router.nft 同构，仅
// WAN_IF（PPPoE 时 ppp0）与 LAN_NET 随配置生成。
func renderNft(c routerConfig) string {
	wan := "eth0"
	if c.WANMode == "pppoe" {
		wan = "ppp0"
	}
	return "#!/usr/sbin/nft -f\n" + genHeader + fmt.Sprintf(`
define WAN_IF = "%s"
define LAN_IF = "br-lan"
define LAN_NET = %s

table inet seed_ac3 {
    chain input {
        type filter hook input priority filter; policy drop;

        iif "lo" accept
        ct state established,related accept
        ct state invalid drop

        # LAN 侧全通（HA 8123、面板 8124、dnsmasq DHCP/DNS 等）。
        iifname $LAN_IF accept

        # WAN 侧只放 DHCP 客户端回包与限速 ICMP，不暴露管理端口。
        iifname "eth0" udp sport 67 udp dport 68 accept
        iifname $WAN_IF ip protocol icmp icmp type echo-request limit rate 5/second accept
    }

    chain forward {
        type filter hook forward priority filter; policy drop;

        ct state established,related accept
        ct state invalid drop

        iifname $LAN_IF oifname $WAN_IF accept
    }

    chain output {
        type filter hook output priority filter; policy accept;
    }

    chain prerouting {
        type nat hook prerouting priority dstnat; policy accept;
    }

    chain postrouting {
        type nat hook postrouting priority srcnat; policy accept;
        oifname $WAN_IF ip saddr $LAN_NET masquerade
    }
}
`, wan, c.networkCIDR())
}

// generateRouterFiles 把生成文件写到 generated/router/（keyfile 0600，
// 目录 0700——含 PPPoE 密码）。
func generateRouterFiles(c routerConfig) error {
	dir := routerGenDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	os.Chmod(dir, 0700)
	files := map[string]struct {
		content string
		mode    os.FileMode
	}{
		"br-lan.nmconnection":    {renderBrLan(c), 0600},
		"wan-dhcp.nmconnection":  {renderWanDHCP(c), 0600},
		"wan-pppoe.nmconnection": {renderWanPPPoE(c), 0600},
		"seed-ac3-lan.conf":      {renderDnsmasq(c), 0644},
		"router.nft":             {renderNft(c), 0644},
	}
	for n := 1; n <= 8; n++ {
		files[fmt.Sprintf("lan%d-slave.nmconnection", n)] = struct {
			content string
			mode    os.FileMode
		}{renderLanSlave(n), 0600}
	}
	for name, f := range files {
		tmp := filepath.Join(dir, name+".tmp")
		if err := os.WriteFile(tmp, []byte(f.content), f.mode); err != nil {
			return err
		}
		if err := os.Chmod(tmp, f.mode); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

func bindMountFile(src, dst string) error {
	// 已 bind 过则跳过，避免重复运行叠挂载
	if mounts, err := os.ReadFile("/proc/mounts"); err == nil {
		for _, line := range strings.Split(string(mounts), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[1] == dst {
				return nil
			}
		}
	}
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("bind 目标不存在 %s: %w", dst, err)
	}
	out, err := runCmd(15*time.Second, "mount", "--bind", src, dst)
	if err != nil {
		return fmt.Errorf("bind %s -> %s 失败: %v %s", src, dst, err, strings.TrimSpace(out))
	}
	return nil
}

// 开机由 seed-ac3-router-config.service 在 NM/dnsmasq/nft 启动前调用：
// 生成配置、把 keyfile 写进 HAOS 的 NM bind 源目录、bind 覆盖
// dnsmasq/nft 只读配置。bind 失败只告警不阻塞启动（退回 rootfs
// 出厂配置仍可达）；生成/写 keyfile 失败返回错误让 unit 显形。
func applyRouterConfig() error {
	c, source := effectiveRouterConfig()
	if err := generateRouterFiles(c); err != nil {
		return err
	}
	if err := os.MkdirAll(nmConnDir, 0700); err != nil {
		return err
	}
	os.Chmod(nmConnDir, 0700)
	names := []string{"br-lan.nmconnection", "wan-dhcp.nmconnection", "wan-pppoe.nmconnection"}
	for n := 1; n <= 8; n++ {
		names = append(names, fmt.Sprintf("lan%d-slave.nmconnection", n))
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(routerGenDir(), name))
		if err != nil {
			return err
		}
		tmp := filepath.Join(nmConnDir, name+".tmp")
		if err := os.WriteFile(tmp, b, 0600); err != nil {
			return err
		}
		if err := os.Chmod(tmp, 0600); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(nmConnDir, name)); err != nil {
			return err
		}
	}
	if os.Getenv("PANEL_ROUTER_BIND") != "0" {
		for src, dst := range map[string]string{
			filepath.Join(routerGenDir(), "seed-ac3-lan.conf"): envOr("PANEL_DNSMASQ_TARGET", "/etc/dnsmasq.d/seed-ac3-lan.conf"),
			filepath.Join(routerGenDir(), "router.nft"):        envOr("PANEL_NFT_TARGET", "/etc/nftables/router.nft"),
		} {
			if err := bindMountFile(src, dst); err != nil {
				fmt.Println("seed-ac3 router-config: 警告:", err)
			}
		}
	}
	fmt.Printf("seed-ac3 router-config: source=%s lan=%s/%d dhcp=%s-%s lease=%dh wan=%s dns=%v\n",
		source, c.LanIP, c.PrefixLen, c.DHCPStart, c.DHCPEnd, c.LeaseHours, c.WANMode, c.DNSUpstream)
	return nil
}

// ---------- API ----------

func sanitizedRouterConfig(c routerConfig) map[string]any {
	return map[string]any{
		"lanIP": c.LanIP, "prefixLen": c.PrefixLen,
		"dhcpStart": c.DHCPStart, "dhcpEnd": c.DHCPEnd, "leaseHours": c.LeaseHours,
		"wanMode": c.WANMode, "pppoeUser": c.PPPoEUser,
		"pppoePasswordSet": c.PPPoEPassword != "",
		"dnsUpstream":      c.DNSUpstream, "updatedAt": c.UpdatedAt,
		"network": c.networkCIDR(),
	}
}

func handleRouterGet(w http.ResponseWriter, r *http.Request) {
	c, source := storedRouterConfig()
	out := map[string]any{
		"config": sanitizedRouterConfig(c), "source": source,
		"factory":        sanitizedRouterConfig(factoryRouterConfig),
		"path":           routerConfigPath(),
		"markerOverride": loadMarkers().RouterConfig == "factory",
	}
	if prev, err := readRouterConfigFile(routerConfigPrevPath()); err == nil {
		out["hasPrev"] = true
		out["prev"] = sanitizedRouterConfig(prev)
	} else {
		out["hasPrev"] = false
	}
	writeJSON(w, 200, out)
}

func handleRouterPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		routerConfig
		ClearPPPoEPassword bool   `json:"clearPppoePassword"`
		Password           string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	c := req.routerConfig
	c.LanIP = strings.TrimSpace(c.LanIP)
	c.DHCPStart = strings.TrimSpace(c.DHCPStart)
	c.DHCPEnd = strings.TrimSpace(c.DHCPEnd)
	for i := range c.DNSUpstream {
		c.DNSUpstream[i] = strings.TrimSpace(c.DNSUpstream[i])
	}
	cur, _ := storedRouterConfig()
	if c.PPPoEPassword == "" && !req.ClearPPPoEPassword {
		c.PPPoEPassword = cur.PPPoEPassword // 留空 = 不改已存密码
	}
	if err := validateRouterConfig(c); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	// 先备份当前生效配置为上一份，再落新配置（回滚通道）
	if err := writeRouterConfigFile(routerConfigPrevPath(), cur); err != nil {
		writeJSON(w, 500, map[string]string{"error": "备份上一份配置失败，未保存: " + err.Error()})
		return
	}
	c.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")
	if err := writeRouterConfigFile(routerConfigPath(), c); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := generateRouterFiles(c); err != nil {
		writeJSON(w, 500, map[string]string{"error": "配置已保存但生成文件失败: " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"message": fmt.Sprintf("路由配置已保存，重启后生效。重启后请用新地址访问：面板 http://%s:8124/ ，HA http://%s:8123/（DHCP 客户端需重连/续租才会拿到新网段地址）。上一份配置已备份，可在本页恢复。",
			c.LanIP, c.LanIP),
		"config": sanitizedRouterConfig(c),
	})
}

func handleRouterRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target   string `json:"target"` // prev | factory
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	cur, _ := storedRouterConfig()
	var target routerConfig
	switch req.Target {
	case "prev":
		prev, err := readRouterConfigFile(routerConfigPrevPath())
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "没有可恢复的上一份配置"})
			return
		}
		target = prev
	case "factory":
		target = factoryRouterConfig
	default:
		writeJSON(w, 400, map[string]string{"error": "target 必须是 prev 或 factory"})
		return
	}
	// 当前配置存为上一份，恢复操作本身可再恢复回来
	if err := writeRouterConfigFile(routerConfigPrevPath(), cur); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	target.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")
	if err := writeRouterConfigFile(routerConfigPath(), target); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := generateRouterFiles(target); err != nil {
		writeJSON(w, 500, map[string]string{"error": "已恢复但生成文件失败: " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"message": fmt.Sprintf("已恢复%s配置，重启后生效。重启后访问：面板 http://%s:8124/ ，HA http://%s:8123/",
			map[string]string{"prev": "上一份", "factory": "出厂"}[req.Target], target.LanIP, target.LanIP),
		"config": sanitizedRouterConfig(target),
	})
}
