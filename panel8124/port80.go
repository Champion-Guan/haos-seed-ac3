// 80 端口归属（dev4）：boot 标记 port80=off|panel|ha，默认 off
// （8124 面板独立，用户未拍板前不替他定默认）。
//
//	panel = 80 反向代理到面板 8124；ha = 80 反向代理到 HA 8123。
//
// 开机由 seed-ac3-port80.service 运行子命令 port80-proxy 按标记
// 生效，标记解析回退 off，改标记后重启生效。
// 注意冲突：若 HA 加载项或其他服务已占 80，本服务会绑定失败并
// 在日志报错（systemd 限次重启），不影响 8124/8123 本身。
package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
)

// force 非空时强制模式（冒烟/排障用：panel8124 port80-proxy panel）。
// off 时打印后正常退出（unit 随之 inactive，不重启）。
func runPort80Proxy(force string) {
	mode := force
	if mode == "" {
		mode = loadMarkers().Port80
	}
	if mode != "panel" && mode != "ha" {
		fmt.Println("seed-ac3 port80: marker port80=off（或非法回退），80 端口不转发")
		return
	}
	target := envOr("PANEL_PORT80_PANEL_TARGET", "127.0.0.1:8124")
	if mode == "ha" {
		target = envOr("PANEL_PORT80_HA_TARGET", "127.0.0.1:8123")
	}
	addr := envOr("PANEL_PORT80_ADDR", ":80")
	backend, err := url.Parse("http://" + target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed-ac3 port80: 目标非法:", err)
		os.Exit(1)
	}
	proxy := httputil.NewSingleHostReverseProxy(backend)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "后端暂不可用（"+mode+" -> "+target+"）: "+err.Error(), http.StatusBadGateway)
	}
	fmt.Printf("seed-ac3 port80: %s -> http://%s（模式 %s）\n", addr, target, mode)
	srv := &http.Server{Addr: addr, Handler: proxy}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-ac3 port80: 监听失败（80 可能已被其他服务占用）:", err)
		os.Exit(1)
	}
}
