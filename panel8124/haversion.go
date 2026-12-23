// HA 版本管理（dev3）：Core/Supervisor/HAOS 版本查看、Core 升/降级、
// 升级前自动备份、备份列表/下载/删除/恢复、一键回滚。
//
// 通道（已核实）：面板以 root 在宿主运行，Supervisor 在宿主暴露 unix
// socket /run/supervisor/supervisor/host/supervisor.sock（宿主 `ha` CLI
// 即走此 socket，见 rootfs /usr/bin/ha）。socket 文件权限即鉴权，
// 无需 token；本文件直接以 HTTP over unix socket 调 Supervisor API，
// 与 `ha core update` / `ha backups new` 等命令等价。
// 冒烟测试可用 PANEL_SUPERVISOR_SOCK 指向 mock socket。
//
// 诚实边界：Core 降级受 Supervisor 与镜像仓库可用性限制——目标版本
// 镜像拉不到、或 Supervisor 判定 update_blocked 时会明确报错，面板
// 原样透传错误，不静默、不假装成功。真机未验证。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

var supervisorSock = envOr("PANEL_SUPERVISOR_SOCK", "/run/supervisor/supervisor/host/supervisor.sock")

func supervisorClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", supervisorSock)
			},
		},
	}
}

type supEnvelope struct {
	Result  string          `json:"result"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

// supCall 调 Supervisor API，返回 data 原始 JSON。错误含 HTTP 状态与
// Supervisor 返回的 message，绝不吞错。
func supCall(method, path string, body any, timeout time.Duration) (json.RawMessage, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://supervisor"+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := supervisorClient(timeout).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Supervisor 不可达（socket %s）: %w", supervisorSock, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var env supEnvelope
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("Supervisor 返回非 JSON（HTTP %d）: %.200s", resp.StatusCode, raw)
	}
	if env.Result != "ok" || resp.StatusCode >= 400 {
		msg := env.Message
		if msg == "" {
			msg = string(raw)
		}
		return nil, fmt.Errorf("Supervisor 拒绝（HTTP %d）: %s", resp.StatusCode, msg)
	}
	return env.Data, nil
}

func supGetMap(path string) (map[string]any, error) {
	data, err := supCall(http.MethodGet, path, nil, 30*time.Second)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return m, nil
}

func strField(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

// ---------- 异步任务（长操作不阻塞面板） ----------

type haJob struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`   // core-update|supervisor-update|backup|restore|rollback|ota-download
	Stage      string   `json:"stage"`  // 当前阶段说明
	Status     string   `json:"status"` // running|done|error
	Error      string   `json:"error,omitempty"`
	StartedAt  string   `json:"startedAt"`
	FinishedAt string   `json:"finishedAt,omitempty"`
	Log        []string `json:"log"`
}

var (
	jobMu      sync.Mutex
	currentJob *haJob
	jobSeq     int
)

// startJob 占用唯一任务槽并异步执行；已有任务在跑时返回错误。
func startJob(kind string, fn func(log func(string), stage func(string)) error) (*haJob, error) {
	jobMu.Lock()
	if currentJob != nil && currentJob.Status == "running" {
		running := currentJob.Kind
		jobMu.Unlock()
		return nil, fmt.Errorf("已有任务在执行（%s），请等它完成", running)
	}
	jobSeq++
	job := &haJob{
		ID: fmt.Sprintf("job-%d", jobSeq), Kind: kind, Status: "running",
		Stage: "开始", StartedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	currentJob = job
	jobMu.Unlock()
	log := func(s string) {
		jobMu.Lock()
		job.Log = append(job.Log, time.Now().Format("15:04:05")+" "+s)
		jobMu.Unlock()
	}
	stage := func(s string) {
		jobMu.Lock()
		job.Stage = s
		jobMu.Unlock()
		log(s)
	}
	go func() {
		err := fn(log, stage)
		jobMu.Lock()
		job.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		if err != nil {
			job.Status = "error"
			job.Error = err.Error()
			job.Stage = "失败"
			job.Log = append(job.Log, "失败: "+err.Error())
		} else {
			job.Status = "done"
			job.Stage = "完成"
		}
		jobMu.Unlock()
	}()
	return job, nil
}

func jobSnapshot() *haJob {
	jobMu.Lock()
	defer jobMu.Unlock()
	if currentJob == nil {
		return nil
	}
	cp := *currentJob
	cp.Log = append([]string{}, currentJob.Log...)
	return &cp
}

// ---------- 回滚记录 ----------

type rollbackRecord struct {
	FromVersion string `json:"fromVersion"` // 升级前 Core 版本
	ToVersion   string `json:"toVersion"`   // 升级目标版本
	BackupSlug  string `json:"backupSlug"`  // 升级前自动备份 slug（可空=当时未备份）
	BackupType  string `json:"backupType"`  // full|partial|""
	At          string `json:"at"`
	Status      string `json:"status"` // recorded|rolled-back
}

func rollbackPath() string { return filepath.Join(stateDir, "ha-rollback.json") }

func loadRollback() *rollbackRecord {
	b, err := os.ReadFile(rollbackPath())
	if err != nil {
		return nil
	}
	var r rollbackRecord
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	return &r
}

func saveRollback(r *rollbackRecord) {
	os.MkdirAll(stateDir, 0700)
	b, _ := json.MarshalIndent(r, "", "  ")
	tmp := rollbackPath() + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil {
		os.Rename(tmp, rollbackPath())
	}
}

// ---------- 版本信息 ----------

func handleHAVersions(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"rollback": loadRollback(), "job": jobSnapshot()}
	core, err := supGetMap("/core/info")
	if err != nil {
		out["error"] = err.Error()
		out["supervisorReachable"] = false
		writeJSON(w, 200, out)
		return
	}
	out["supervisorReachable"] = true
	out["core"] = map[string]any{
		"version": strField(core, "version"), "versionLatest": strField(core, "version_latest"),
		"updateAvailable": core["update_available"], "state": strField(core, "state"),
		"machine": strField(core, "machine"), "arch": strField(core, "arch"),
	}
	if sup, err := supGetMap("/supervisor/info"); err == nil {
		out["supervisor"] = map[string]any{
			"version": strField(sup, "version"), "versionLatest": strField(sup, "version_latest"),
			"updateAvailable": sup["update_available"], "channel": strField(sup, "channel"),
		}
	} else {
		out["supervisorError"] = err.Error()
	}
	if osInfo, err := supGetMap("/os/info"); err == nil {
		out["os"] = map[string]any{
			"version": strField(osInfo, "version"), "versionLatest": strField(osInfo, "version_latest"),
			"updateAvailable": osInfo["update_available"], "board": strField(osInfo, "board"),
		}
	} else {
		// HAOS 版本以 os-release 兜底（OTA 通道是我们自己的 raucb）
		out["os"] = map[string]any{"version": osRelease()["VERSION_ID"], "note": "Supervisor /os/info 不可用: " + err.Error()}
	}
	writeJSON(w, 200, out)
}

func handleHAJob(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"job": jobSnapshot()})
}

// ---------- 备份 ----------

var slugRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var versionRe = regexp.MustCompile(`^[0-9]{4}\.[0-9]{1,2}\.[0-9]{1,3}([.-][A-Za-z0-9.-]+)?$|^latest$`)

func handleHABackupsGet(w http.ResponseWriter, r *http.Request) {
	data, err := supCall(http.MethodGet, "/backups", nil, 30*time.Second)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	var parsed struct {
		Backups []map[string]any `json:"backups"`
	}
	json.Unmarshal(data, &parsed)
	if parsed.Backups == nil {
		parsed.Backups = []map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"backups": parsed.Backups})
}

// createBackup 同步创建备份（在任务 goroutine 内调用），返回 slug。
// backupType: full | partial（partial = 仅 HA 配置，不含加载项数据）
func createBackup(name, backupType string, stage func(string)) (string, error) {
	var path string
	var body map[string]any
	switch backupType {
	case "full":
		path = "/backups/new/full"
		body = map[string]any{"name": name}
	case "partial":
		path = "/backups/new/partial"
		body = map[string]any{"name": name, "homeassistant": true, "folders": []string{}, "addons": []string{}}
	default:
		return "", fmt.Errorf("未知备份类型: %s", backupType)
	}
	stage("正在创建" + map[string]string{"full": "完整", "partial": "部分（仅 HA 配置）"}[backupType] + "备份「" + name + "」…")
	data, err := supCall(http.MethodPost, path, body, 60*time.Minute)
	if err != nil {
		return "", fmt.Errorf("创建备份失败: %w", err)
	}
	var res struct {
		Slug string `json:"slug"`
	}
	json.Unmarshal(data, &res)
	if res.Slug == "" {
		return "", fmt.Errorf("备份已创建但 Supervisor 未返回 slug，无法记录回滚点（原始返回: %.200s）", data)
	}
	stage("备份完成，slug=" + res.Slug)
	return res.Slug, nil
}

func handleHABackupCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Type     string `json:"type"` // full|partial
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if req.Type != "full" && req.Type != "partial" {
		writeJSON(w, 400, map[string]string{"error": "备份类型必须是 full 或 partial"})
		return
	}
	if req.Name == "" {
		req.Name = "panel-" + time.Now().Format("20060102-150405")
	}
	job, err := startJob("backup", func(log, stage func(string)) error {
		_, err := createBackup(req.Name, req.Type, stage)
		return err
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "备份已开始", "job": job})
}

func handleHABackupDownload(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Query().Get("slug")
	if !slugRe.MatchString(slug) {
		writeJSON(w, 400, map[string]string{"error": "slug 非法"})
		return
	}
	req, _ := http.NewRequest(http.MethodGet, "http://supervisor/backups/"+slug+"/download", nil)
	resp, err := supervisorClient(30 * time.Minute).Do(req)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "Supervisor 不可达: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeJSON(w, 502, map[string]string{"error": fmt.Sprintf("下载失败（HTTP %d）: %.300s", resp.StatusCode, raw)})
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", `attachment; filename="homeassistant-backup-`+slug+`.tar"`)
	io.Copy(w, resp.Body)
}

func handleHABackupDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug     string `json:"slug"`
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if !slugRe.MatchString(req.Slug) {
		writeJSON(w, 400, map[string]string{"error": "slug 非法"})
		return
	}
	if _, err := supCall(http.MethodDelete, "/backups/"+req.Slug, nil, 5*time.Minute); err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"message": "备份已删除: " + req.Slug})
}

func restoreBackup(slug, backupType string, stage func(string)) error {
	path := "/backups/" + slug + "/restore/full"
	body := map[string]any{}
	if backupType == "partial" {
		path = "/backups/" + slug + "/restore/partial"
		body = map[string]any{"homeassistant": true, "folders": []string{}, "addons": []string{}}
	}
	stage("正在恢复备份 " + slug + "（HA 将重启，期间 8123 不可用）…")
	if _, err := supCall(http.MethodPost, path, body, 60*time.Minute); err != nil {
		return fmt.Errorf("恢复备份失败: %w", err)
	}
	stage("备份恢复完成")
	return nil
}

func handleHABackupRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug     string `json:"slug"`
		Type     string `json:"type"` // full|partial，缺省 full
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if !slugRe.MatchString(req.Slug) {
		writeJSON(w, 400, map[string]string{"error": "slug 非法"})
		return
	}
	if req.Type == "" {
		req.Type = "full"
	}
	job, err := startJob("restore", func(log, stage func(string)) error {
		return restoreBackup(req.Slug, req.Type, stage)
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "恢复已开始，HA 将重启", "job": job})
}

// ---------- Core 升/降级 + 回滚 ----------

func coreUpdate(version string, stage func(string)) error {
	body := map[string]any{}
	if version != "" && version != "latest" {
		body["version"] = version
	}
	stage("正在切换 Core 到 " + version + "（拉镜像+重启，视网络几分钟到十几分钟）…")
	if _, err := supCall(http.MethodPost, "/core/update", body, 60*time.Minute); err != nil {
		return fmt.Errorf("Core 切换失败（目标版本镜像可能拉不到或被 Supervisor 拦截）: %w", err)
	}
	// 核对实际版本，不假装成功
	if core, err := supGetMap("/core/info"); err == nil {
		now := strField(core, "version")
		stage("Core 当前版本: " + now)
		if version != "latest" && version != "" && now != version {
			return fmt.Errorf("Supervisor 返回成功但 Core 版本为 %s，与目标 %s 不一致", now, version)
		}
	}
	return nil
}

func handleHACoreUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version    string `json:"version"`    // latest 或指定版本如 2026.11.3（可降级）
		Backup     string `json:"backup"`     // full|partial|none，升级前自动备份
		Password   string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if req.Version == "" {
		req.Version = "latest"
	}
	if !versionRe.MatchString(req.Version) {
		writeJSON(w, 400, map[string]string{"error": "版本号格式非法（示例 2026.12.1 或 latest）"})
		return
	}
	if req.Backup == "" {
		req.Backup = "full"
	}
	if req.Backup != "full" && req.Backup != "partial" && req.Backup != "none" {
		writeJSON(w, 400, map[string]string{"error": "backup 必须是 full/partial/none"})
		return
	}
	job, err := startJob("core-update", func(log, stage func(string)) error {
		core, err := supGetMap("/core/info")
		if err != nil {
			return err
		}
		from := strField(core, "version")
		target := req.Version
		if target == "latest" {
			target = strField(core, "version_latest")
			if target == "" {
				return fmt.Errorf("Supervisor 未提供最新版本号，无法升级到 latest")
			}
			if target == from {
				return fmt.Errorf("已是最新版本 %s，无需升级", from)
			}
		}
		stage(fmt.Sprintf("Core %s → %s", from, target))
		rec := &rollbackRecord{
			FromVersion: from, ToVersion: target,
			At: time.Now().Format("2006-01-02 15:04:05"), Status: "recorded",
		}
		if req.Backup != "none" {
			slug, err := createBackup(fmt.Sprintf("pre-core-%s-to-%s", from, target), req.Backup, stage)
			if err != nil {
				return fmt.Errorf("升级前备份失败，已中止升级（未做任何更改）: %w", err)
			}
			rec.BackupSlug = slug
			rec.BackupType = req.Backup
		} else {
			stage("警告：按选择跳过升级前备份，回滚将只有切版本、无配置恢复")
		}
		// 先落回滚记录再动手：中途断电/失败也能在面板看到回滚点
		saveRollback(rec)
		if err := coreUpdate(target, stage); err != nil {
			return fmt.Errorf("%w（回滚点已记录：旧版本 %s，备份 %s）", err, from, rec.BackupSlug)
		}
		stage(fmt.Sprintf("升级完成。可在面板一键回滚到 %s", from))
		return nil
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "Core 切换已开始", "job": job})
}

func handleHASupervisorUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version  string `json:"version"`
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	if req.Version != "" && !versionRe.MatchString(req.Version) {
		writeJSON(w, 400, map[string]string{"error": "版本号格式非法"})
		return
	}
	job, err := startJob("supervisor-update", func(log, stage func(string)) error {
		body := map[string]any{}
		if req.Version != "" && req.Version != "latest" {
			body["version"] = req.Version
		}
		stage("正在更新 Supervisor…")
		if _, err := supCall(http.MethodPost, "/supervisor/update", body, 30*time.Minute); err != nil {
			return fmt.Errorf("Supervisor 更新失败: %w", err)
		}
		if sup, err := supGetMap("/supervisor/info"); err == nil {
			stage("Supervisor 当前版本: " + strField(sup, "version"))
		}
		return nil
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "Supervisor 更新已开始", "job": job})
}

// 一键回滚：恢复升级前备份（若有）+ 切回旧 Core 版本。每步核对，
// 失败明确报错并停在该步，不静默继续。
func handleHARollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if readJSON(r, &req) != nil || !checkPassword(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "密码不正确"})
		return
	}
	rec := loadRollback()
	if rec == nil || rec.FromVersion == "" {
		writeJSON(w, 400, map[string]string{"error": "没有回滚记录（尚未通过面板升级过 Core）"})
		return
	}
	job, err := startJob("rollback", func(log, stage func(string)) error {
		stage(fmt.Sprintf("回滚：Core 切回 %s（升级前版本）", rec.FromVersion))
		if rec.BackupSlug != "" {
			if err := restoreBackup(rec.BackupSlug, rec.BackupType, stage); err != nil {
				return fmt.Errorf("回滚第 1 步（恢复备份）失败，未继续切版本: %w", err)
			}
		} else {
			stage("无升级前备份，跳过配置恢复，只切 Core 版本")
		}
		// 恢复备份可能已把 Core 带回旧版本，先核对再决定是否切换
		core, err := supGetMap("/core/info")
		if err != nil {
			return fmt.Errorf("回滚第 2 步前读取 Core 版本失败: %w", err)
		}
		if now := strField(core, "version"); now == rec.FromVersion {
			stage("Core 已是 " + now + "，无需再切版本")
		} else {
			if err := coreUpdate(rec.FromVersion, stage); err != nil {
				return fmt.Errorf("回滚第 2 步（切回旧 Core %s）失败，配置已恢复但版本未切回: %w", rec.FromVersion, err)
			}
		}
		rec.Status = "rolled-back"
		saveRollback(rec)
		stage("回滚完成，Core 已回到 " + rec.FromVersion)
		return nil
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"message": "回滚已开始", "job": job})
}

