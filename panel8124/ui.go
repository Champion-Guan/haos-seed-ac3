package main

const indexHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>SEED AC3 管理面板</title>
<style>
:root{--bg:#f2f4f7;--card:#fff;--text:#1a2233;--muted:#6b7686;--accent:#0a7cff;--danger:#d93025;--ok:#188038;--border:#e3e8ef}
@media(prefers-color-scheme:dark){:root{--bg:#12161d;--card:#1c222c;--text:#e8ecf2;--muted:#93a0b4;--border:#2c3542}}
*{box-sizing:border-box}body{margin:0;font-family:-apple-system,"PingFang SC","Microsoft YaHei",sans-serif;background:var(--bg);color:var(--text)}
header{background:var(--card);border-bottom:1px solid var(--border);padding:14px 20px;display:flex;align-items:center;gap:12px;flex-wrap:wrap}
header h1{font-size:18px;margin:0}header .sub{color:var(--muted);font-size:13px}
header .sp{flex:1}
nav{display:flex;gap:6px;padding:12px 20px 0;flex-wrap:wrap}
nav button{border:1px solid var(--border);background:var(--card);color:var(--text);padding:8px 16px;border-radius:999px;cursor:pointer;font-size:14px}
nav button.on{background:var(--accent);color:#fff;border-color:var(--accent)}
main{padding:16px 20px 40px;max-width:1100px;margin:0 auto}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(230px,1fr));gap:14px}
.card{background:var(--card);border:1px solid var(--border);border-radius:14px;padding:16px}
.card h3{margin:0 0 10px;font-size:14px;color:var(--muted);font-weight:600}
.big{font-size:30px;font-weight:700}.unit{font-size:14px;color:var(--muted)}
.bar{height:8px;background:var(--border);border-radius:4px;overflow:hidden;margin-top:8px}
.bar i{display:block;height:100%;background:var(--accent)}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{text-align:left;padding:7px 8px;border-bottom:1px solid var(--border);word-break:break-all}
th{color:var(--muted);font-weight:600}
.btn{background:var(--accent);color:#fff;border:0;padding:9px 18px;border-radius:9px;cursor:pointer;font-size:14px}
.btn.ghost{background:transparent;color:var(--text);border:1px solid var(--border)}
.btn.danger{background:var(--danger)}
.btn:disabled{opacity:.5}
input,select,textarea{width:100%;padding:10px;border:1px solid var(--border);border-radius:9px;background:var(--card);color:var(--text);font-size:14px;margin:6px 0 12px}
label{font-size:13px;color:var(--muted)}
pre{background:#0d1117;color:#c9d1d9;padding:14px;border-radius:10px;overflow:auto;font-size:12px;max-height:55vh;white-space:pre-wrap;word-break:break-all}
.tag{display:inline-block;padding:2px 9px;border-radius:999px;font-size:12px;background:var(--border)}
.tag.ok{background:#e6f4ea;color:var(--ok)}.tag.bad{background:#fce8e6;color:var(--danger)}
.center{max-width:400px;margin:8vh auto;padding:0 16px}
.warn{background:#fef7e0;color:#7a5c00;border-radius:10px;padding:12px 14px;font-size:13px;margin-bottom:14px}
@media(prefers-color-scheme:dark){.warn{background:#3a320f;color:#f2d57e}}
.row{display:flex;gap:10px;flex-wrap:wrap;align-items:center}
.hidden{display:none}.mt{margin-top:14px}.muted{color:var(--muted);font-size:13px}
</style></head><body>
<header><h1>SEED AC3 管理面板</h1><span class="sub" id="hdrSub">8124 · 仅限局域网使用，请勿映射到公网</span>
<span class="sp"></span><button class="btn ghost hidden" id="logoutBtn" onclick="logout()">退出登录</button></header>

<div class="center hidden" id="authView">
  <div class="card">
    <h3 id="authTitle">登录</h3>
    <div class="warn hidden" id="setupWarn">首次使用：请立即设置管理员密码。设置完成前，局域网内任何人都能抢先设置——请在接入不可信网络前完成。</div>
    <label>管理员密码</label><input type="password" id="pw" autocomplete="current-password">
    <div id="confirmWrap" class="hidden"><label>再次输入</label><input type="password" id="pw2"></div>
    <button class="btn" style="width:100%" id="authBtn" onclick="doAuth()">登录</button>
    <p class="muted" id="authMsg"></p>
  </div>
</div>

<div id="appView" class="hidden">
<nav id="tabs">
  <button data-t="overview" class="on">概览</button><button data-t="network">网络与路由</button>
  <button data-t="docker">HA 与容器</button><button data-t="haversion">HA 版本</button><button data-t="logs">日志</button>
  <button data-t="mirrors">镜像源</button><button data-t="markers">标记与首装</button><button data-t="ota">系统升级</button>
  <button data-t="addons">加载项</button><button data-t="apcenter">配网中心</button><button data-t="advanced">蓝牙·DoH·代理</button><button data-t="system">系统</button>
</nav>
<main>
<section id="tab-overview"><div class="grid" id="statGrid"></div>
  <div class="card mt"><h3>磁盘</h3><table id="diskTbl"></table></div></section>

<section id="tab-network" class="hidden">
  <div class="card"><h3>网口</h3><div style="overflow:auto"><table id="ifaceTbl"></table></div>
  <p class="muted" id="gwLine"></p></div>
  <div class="card mt"><h3>DHCP 租约（LAN 客户端）</h3><table id="leaseTbl"></table></div>
  <div class="card mt"><h3>路由配置（LAN / DHCP / WAN / DNS）</h3>
  <div class="warn">改网段防失联：保存只落盘、<b>重启后生效</b>，保存前自动备份上一份配置。重启后请用<b>新网关地址</b>访问面板与 HA，DHCP 客户端需重连/续租。若改错失联：用 HA 终端/SSH/网页终端删除 <b>/mnt/overlay/seed-ac3-panel/router.json</b> 后重启，或把 boot 标记 <b>router_config</b> 改为 <b>factory</b> 后重启，均恢复出厂网段 192.168.50.1/24。</div>
  <p class="muted" id="rcMeta">加载中…</p>
  <label>网关 IP（LAN 地址）</label><input id="rcLanIP" placeholder="192.168.50.1">
  <label>掩码前缀（16–30，如 24 = 255.255.255.0）</label><input id="rcPrefix" type="number" min="16" max="30">
  <label>DHCP 范围起始</label><input id="rcDhcpStart" placeholder="192.168.50.100">
  <label>DHCP 范围结束</label><input id="rcDhcpEnd" placeholder="192.168.50.200">
  <label>DHCP 租期（小时，1–720）</label><input id="rcLease" type="number" min="1" max="720">
  <label>WAN 模式（DHCP 与 PPPoE 二选一）</label>
  <select id="rcWanMode"><option value="dhcp">DHCP（自动获取）</option><option value="pppoe">PPPoE（宽带拨号）</option></select>
  <div id="rcPppoeWrap" class="hidden">
  <label>PPPoE 账号</label><input id="rcPppoeUser" autocomplete="off">
  <label>PPPoE 密码（留空 = 不改已存密码）</label><input type="password" id="rcPppoePass" autocomplete="new-password">
  </div>
  <label>DNS 上游（逗号分隔，1–4 个；出厂 223.5.5.5, 119.29.29.29）</label>
  <input id="rcDns" placeholder="223.5.5.5, 119.29.29.29">
  <label>管理员密码（确认）</label><input type="password" id="rcPw">
  <div class="row"><button class="btn" onclick="saveRouter()">保存路由配置（重启生效）</button>
  <button class="btn ghost" id="rcPrevBtn" onclick="rollbackRouter('prev')">恢复上一份配置</button>
  <button class="btn ghost" onclick="rollbackRouter('factory')">恢复出厂配置</button></div>
  <p class="muted" id="rcMsg"></p></div>
</section>

<section id="tab-docker" class="hidden">
  <div class="card"><h3>Supervisor / Docker</h3><p id="dockerMeta" class="muted"></p>
  <div style="overflow:auto"><table id="contTbl"></table></div>
  <label>管理员密码（容器启停/重启确认）</label><input type="password" id="contPw">
  <p class="muted" id="contMsg">核心容器（Supervisor/HA）停止/重启需二次确认；日志/资源占用只读。</p>
  <pre id="contLog" class="hidden"></pre>
  <div class="row mt"><button class="btn ghost" onclick="act('restart-supervisor','重启 Supervisor？HA 会短暂中断。')">重启 Supervisor</button>
  <a class="btn" style="text-decoration:none" id="haLink" target="_blank">打开 Home Assistant (8123)</a></div></div>
</section>


<section id="tab-haversion" class="hidden">
  <div class="card"><h3>版本</h3><p class="muted" id="haVerMeta">加载中…</p>
  <table id="haVerTbl"></table>
  <div class="row mt"><button class="btn ghost" onclick="loadHAVersions()">刷新版本</button>
  <button class="btn ghost" onclick="supUpdate()">更新 Supervisor 到最新</button></div>
  <p class="muted">HAOS 系统本身走「系统升级」页的 OTA 包；这里管 Core 与 Supervisor。降级受 Supervisor 与镜像仓库可用性限制，失败会明确报错。</p></div>
  <div class="card mt"><h3>Core 升级 / 降级</h3>
  <label>目标版本（latest = 最新；填具体版本可升也可降，如 2026.11.3）</label>
  <input id="coreVer" value="latest">
  <label>升级前自动备份</label><select id="coreBackup">
    <option value="full">完整备份（推荐）</option>
    <option value="partial">部分备份（仅 HA 配置）</option>
    <option value="none">不备份（回滚只能切版本）</option></select>
  <label>管理员密码（确认）</label><input type="password" id="haPw">
  <div class="row"><button class="btn" onclick="coreUpdate()">开始切换 Core</button>
  <button class="btn danger" id="rollbackBtn" onclick="haRollback()">一键回滚到升级前</button></div>
  <p class="muted" id="rollbackInfo"></p></div>
  <div class="card mt"><h3>任务进度</h3><p class="muted" id="jobMeta">无任务</p>
  <pre id="jobLog" class="hidden"></pre></div>
  <div class="card mt"><h3>备份</h3>
  <div class="row"><input id="bkName" placeholder="备份名（留空自动）" style="width:auto;flex:1;margin:0">
  <select id="bkType" style="width:auto;margin:0"><option value="full">完整</option><option value="partial">部分（仅配置）</option></select>
  <button class="btn" onclick="backupCreate()">新建备份</button>
  <button class="btn ghost" onclick="loadBackups()">刷新列表</button></div>
  <div style="overflow:auto"><table id="bkTbl" class="mt"></table></div>
  <p class="muted" id="bkMsg"></p></div>
</section>
<section id="tab-addons" class="hidden">
  <div class="card"><h3>已装加载项版本</h3><p class="muted" id="addonMeta">加载中…</p>
  <div style="overflow:auto"><table id="addonTbl"></table></div>
  <label>管理员密码（触发更新确认）</label><input type="password" id="addonPw">
  <div class="row mt"><button class="btn ghost" onclick="loadAddons()">刷新</button></div>
  <p class="muted" id="addonMsg"></p></div>
</section>
<section id="tab-apcenter" class="hidden">
  <div class="card"><h3>配网中心（自写）</h3><div class="warn" id="apBoundary">加载中…</div>
  <h4>发现的 LAN 设备 / 疑似 AP</h4><div style="overflow:auto"><table id="apDiscTbl"></table></div>
  <h4>登记的 AP</h4><div style="overflow:auto"><table id="apTbl"></table></div>
  <label>AP 名称</label><input id="apName"><label>AP IP</label><input id="apIP" placeholder="192.168.50.2">
  <label>备注</label><input id="apNote">
  <label>管理员密码（确认）</label><input type="password" id="apPw">
  <div class="row"><button class="btn" onclick="apAdd()">登记 AP</button>
  <button class="btn ghost" onclick="loadAPCenter()">重新发现</button></div>
  <p class="muted" id="apMsg"></p></div>
  <div class="card mt"><h3>WiFi 配置模板</h3>
  <label>SSID</label><input id="wifiSsid"><label>密码（留空不改已存）</label><input type="password" id="wifiPw">
  <label>加密</label><select id="wifiEnc"><option value="wpa2wpa3">WPA2/WPA3</option><option value="wpa2">WPA2</option><option value="wpa3">WPA3</option><option value="open">开放</option></select>
  <label>频段</label><select id="wifiBand"><option value="dual">双频</option><option value="2.4">2.4GHz</option><option value="5">5GHz</option></select>
  <label>信道（留空自动）</label><input id="wifiCh">
  <label>2.4G 信道/功率/频宽</label><input id="wifiCh24" placeholder="信道"><input id="wifiPow24" placeholder="功率 如 20dBm/高">
  <select id="wifiBw24"><option value="">频宽自动</option><option>20</option><option>40</option></select>
  <label>5G 信道/功率/频宽</label><input id="wifiCh5" placeholder="信道"><input id="wifiPow5" placeholder="功率">
  <select id="wifiBw5"><option value="">频宽自动</option><option>20</option><option>40</option><option>80</option><option>160</option></select>
  <label>访客 SSID（启用填 SSID，密码留空不改）</label><input id="wifiGuestSsid"><input type="password" id="wifiGuestPw" placeholder="访客密码">
  <label>IoT SSID（默认隐藏，配网窗口分钟）</label><input id="wifiIotSsid"><input type="password" id="wifiIotPw" placeholder="IoT 密码">
  <input id="wifiIotWin" placeholder="配网窗口分钟，默认15">
  <div class="row"><button class="btn" onclick="wifiSave()">保存模板</button>
  <button class="btn ghost" onclick="wifiExport()">导出配置 JSON（含密码）</button></div>
  <p class="muted">保存后请在各 AP 管理页手工填入；自动下发依赖官方 CSDP 专有协议，本面板做不了。</p></div>
  <div class="card mt"><h3>AP 分组（模板按组关联）</h3>
  <div style="overflow:auto"><table id="apGroupTbl"></table></div>
  <label>分组名</label><input id="grpName"><label>分组模板 SSID（留空不设模板）</label><input id="grpSsid">
  <label>分组模板密码（留空不改）</label><input type="password" id="grpPw">
  <div class="row"><button class="btn" onclick="grpSave()">保存分组</button></div>
  <p class="muted">登记 AP 时在上方备注外可用 CLI/接口归组；分组模板随导出 JSON 一起导出，手工填入该组 AP。</p></div>
  <div class="card mt"><h3>终端列表</h3>
  <div style="overflow:auto"><table id="termTbl"></table></div></div>
  <div class="card mt"><h3>网络诊断</h3>
  <div class="row"><button class="btn" onclick="runDiag()">运行诊断</button></div>
  <div style="overflow:auto"><table id="diagTbl"></table></div>
  <p class="muted" id="diagNote"></p></div>
  <div class="card mt"><h3>AP 固件仓库登记（只登记不下发）</h3>
  <div style="overflow:auto"><table id="fwTbl"></table></div>
  <label>型号</label><input id="fwModel"><label>版本</label><input id="fwVer">
  <label>文件名</label><input id="fwFile"><label>SHA256（可选）</label><input id="fwSha">
  <div class="row"><button class="btn" onclick="fwAdd()">登记固件</button></div>
  <p class="muted">自动升级下发走官方 CSDP 专有协议，做不了；此处仅登记版本与校验和，升级请在 AP 管理页手工进行。</p></div>
  <div class="card mt"><h3>PoE / 温度 / 风扇</h3><p class="muted" id="poeNote"></p>
  <div style="overflow:auto"><table id="poeTbl"></table></div></div>
</section>
<section id="tab-advanced" class="hidden">
  <div class="card"><h3>蓝牙</h3><p class="muted" id="btMeta">加载中…</p><table id="btTbl"></table>
  <button class="btn ghost" onclick="loadBluetooth()">刷新</button></div>
  <div class="card mt"><h3>DNS over HTTPS 上游</h3><p class="muted" id="dohNote"></p>
  <label>开关</label><select id="dohOn"><option value="off">关（默认，普通 DNS）</option><option value="on">开（DoH 加密查询）</option></select>
  <label>DoH 源</label><select id="dohProv"><option value="alidns">阿里 AliDNS</option><option value="dnspod">腾讯 DNSPod</option></select>
  <label>管理员密码（确认）</label><input type="password" id="dohPw">
  <button class="btn" onclick="saveDoH()">保存并生效</button><p class="muted" id="dohMsg"></p></div>
  <div class="card mt"><h3>系统级代理</h3><p class="muted" id="proxyNote"></p>
  <label>开关</label><select id="proxyOn"><option value="off">关</option><option value="on">开</option></select>
  <label>代理地址 http://host:port</label><input id="proxyUrl" placeholder="http://192.168.50.10:7890">
  <label>不走代理 no_proxy</label><input id="proxyNo">
  <label>管理员密码（确认）</label><input type="password" id="proxyPw">
  <button class="btn" onclick="saveProxy()">保存</button><p class="muted" id="proxyMsg"></p></div>
</section>
<section id="tab-logs" class="hidden">
  <div class="card"><div class="row">
    <select id="logUnit" style="width:auto;margin:0">
      <option value="all">全部</option><option value="supervisor">Supervisor</option>
      <option value="docker">Docker</option><option value="network">NetworkManager</option>
      <option value="dnsmasq">dnsmasq (DHCP)</option><option value="router">路由 nftables</option>
      <option value="rauc">RAUC 升级</option><option value="panel">本面板</option>
      <option value="definst">首启自动装</option><option value="markers">Boot 标记</option><option value="autoscan">镜像测速</option><option value="bootcheck">开机自检</option><option value="ttyd">网页终端</option><option value="routerconfig">路由配置应用</option><option value="port80">80 端口转发</option></select>
    <button class="btn" onclick="loadLogs()">刷新日志</button></div>
  <pre id="logPre" class="mt">加载中…</pre></div>
</section>

<section id="tab-mirrors" class="hidden">
  <div class="card"><h3>镜像加速源</h3>
  <p class="muted">影响 Docker Hub / ghcr.io 等镜像拉取速度（加载项、Supervisor/Core 更新）。第三方镜像站可能随时失效，可随时切回官方源。</p>
  <label>方案</label><select id="mProfile">
    <option value="cn">国内加速（预置）</option><option value="official">官方源（不加速）</option>
    <option value="custom">自定义</option></select>
  <div id="mCustom" class="hidden">
    <label>Docker Hub 镜像（每行一个 https 地址）</label><textarea id="mDocker" rows="3"></textarea>
    <label>ghcr.io 镜像</label><input id="mGhcr" placeholder="https://ghcr.nju.edu.cn">
    <label>quay.io 镜像</label><input id="mQuay"><label>gcr.io 镜像</label><input id="mGcr">
  </div>
  <p class="muted" id="mCurrent"></p>
  <label>管理员密码（确认）</label><input type="password" id="mPw">
  <div class="row"><button class="btn" onclick="saveMirrors('later')">保存（下次重启生效）</button>
  <button class="btn ghost" onclick="saveMirrors('now')">保存并立即应用（重启 Docker）</button></div>
  <p class="muted" id="mMsg"></p></div>
  <div class="card mt"><h3>镜像测速选优</h3>
  <p class="muted">并发探测预置镜像站延迟。开机自动测速由标记 autoscan 控制（docker 启动前，45 秒超时）；这里可手动测速，应用重排需密码确认，重启或立即应用后生效。</p>
  <div class="row"><button class="btn ghost" onclick="scanMirrors(false)">只测速</button>
  <button class="btn" onclick="scanMirrors(true)">测速并按延迟重排</button></div>
  <table id="scanTbl" class="mt"></table><p class="muted" id="scanMsg"></p></div>
</section>

<section id="tab-markers" class="hidden">
  <div class="card"><h3>Boot 标记（seed-ac3.txt）</h3>
  <p class="muted">标记文件在 boot 分区，改标记改开机行为、免重编镜像，OTA 升级时保留；刷机前在电脑上也能改。保存后重启生效。标记缺失/损坏时系统回退安全默认（官方源、不自动装）。</p>
  <p class="muted" id="mkPath"></p><p class="muted" id="mkWarn"></p>
  <label>区域 zone</label><select id="mkZone"><option value="cn">cn（国内）</option><option value="global">global</option></select>
  <label>镜像源默认 mirrors（面板手动改过镜像后以面板为准）</label>
  <select id="mkMirrors"><option value="cn">国内加速</option><option value="official">官方源</option></select>
  <label>首启自动装 definst</label>
  <select id="mkDefinst"><option value="on">开（首启自动装清单）</option><option value="off">关</option></select>
  <label>自动装清单（来源均为公开 GitHub 仓库；涂鸦为 HA 内置集成无需装）</label>
  <div id="mkItems"></div>
  <label>开机镜像测速 autoscan（docker 启动前测速重排镜像顺序）</label>
  <select id="mkAutoscan"><option value="on">开</option><option value="off">关</option></select>
  <label>首装添加的加载项仓库 addon_repos（definst 开时经 Supervisor 添加，只加仓库不装加载项；已存在跳过）</label>
  <div id="mkRepos"></div>
  <label>80 端口归属 port80（默认关，8124 独立；改后重启生效）</label>
  <select id="mkPort80"><option value="off">关（80 不转发）</option>
  <option value="panel">转到本面板 8124</option><option value="ha">转到 Home Assistant 8123</option></select>
  <p class="muted">注意：若某个加载项或其他服务已占用 80 端口，开启转发会绑定失败（日志页「80 端口转发」可见），8124/8123 本身不受影响；冲突时改回关或停掉占 80 的服务。</p>
  <label>路由配置来源 router_config（防失联）</label>
  <select id="mkRouterConfig"><option value="panel">用面板保存的路由配置</option>
  <option value="factory">强制出厂网段 192.168.50.1/24（忽略面板配置）</option></select>
  <label>面板语言 lang</label><select id="mkLang"><option value="zh-CN">简体中文</option><option value="en">English</option></select>
  <label>GitHub 下载代理 github_proxy（可选，留空直连）</label>
  <input id="mkProxy" placeholder="https://ghfast.top">
  <label>管理员密码（确认）</label><input type="password" id="mkPw">
  <button class="btn" onclick="saveMarkers()">保存标记（重启生效）</button>
  <p class="muted" id="mkMsg"></p></div>
  <div class="card mt"><h3>首启自动装状态</h3>
  <p class="muted" id="dfState">加载中…</p>
  <table id="dfTbl"></table>
  <div class="row mt"><button class="btn ghost" onclick="definstAct('retry')">重试自动装</button>
  <button class="btn ghost" onclick="definstAct('reset')">重置状态（下次开机重跑）</button></div>
  <p class="muted" id="dfMsg"></p></div>
</section>

<section id="tab-ota" class="hidden">
  <div class="card"><h3>OTA 升级（.raucb）</h3>
  <p class="muted">上传自签升级包，校验通过后安装到备用分区，重启切换；失败不影响当前系统。</p>
  <input type="file" id="otaFile" accept=".raucb">
  <label>管理员密码（确认）</label><input type="password" id="otaPw">
  <div class="row"><button class="btn" onclick="otaUpload()">上传并校验</button>
  <button class="btn danger hidden" id="otaInstallBtn" onclick="otaInstall()">确认安装升级</button></div>
  <pre id="otaLog" class="mt hidden"></pre></div>
  <div class="card mt"><h3>在线检查更新（GitHub Releases）</h3>
  <p class="muted">从项目 GitHub 仓库最新 Release 发现新版（stable.json 版本文件优先），下载 .raucb 并校验后，在上方确认安装。</p>
  <div class="row"><button class="btn ghost" onclick="otaCheck()">检查更新</button>
  <button class="btn hidden" id="otaDlBtn" onclick="otaDownload()">下载升级包</button></div>
  <p class="muted" id="otaCheckMsg"></p></div>
</section>

<section id="tab-system" class="hidden">
  <div class="card"><h3>电源</h3><div class="row">
    <button class="btn ghost" onclick="act('reboot','确认重启设备？路由与 HA 都会中断约一分钟。')">重启设备</button>
    <button class="btn danger" onclick="act('shutdown','确认关机？关机后需手动通电恢复。')">关机</button></div></div>
  <div class="card mt"><h3>修改管理员密码</h3>
    <label>原密码</label><input type="password" id="oldPw">
    <label>新密码（至少 8 位）</label><input type="password" id="newPw">
    <label>再次输入</label><input type="password" id="newPw2">
    <button class="btn" onclick="changePw()">修改密码</button><p class="muted" id="pwMsg"></p></div>
  <div class="card mt"><h3>网页终端 ttyd（7681）</h3>
  <p class="muted" id="ttydMeta">加载中…</p>
  <p class="muted">默认关闭。开启后为 root shell，随机口令 basic auth，口令只显示一次。用完请关闭，勿映射公网。</p>
  <div class="row"><button class="btn" onclick="ttydAct('enable')">开启并生成口令</button>
  <button class="btn ghost" onclick="ttydAct('regen')">重置口令</button>
  <button class="btn danger" onclick="ttydAct('disable')">关闭</button></div>
  <p class="muted" id="ttydMsg"></p></div>
  <div class="card mt"><h3>开机自检</h3>
  <div class="row"><button class="btn ghost" onclick="loadBootCheck()">重新自检</button></div>
  <table id="bootTbl" class="mt"></table><p class="muted" id="bootMeta"></p></div>
</section>
</main></div>

<script>
let needSetup=false, otaName="";
const $=id=>document.getElementById(id);
async function api(path,opts){const r=await fetch(path,opts);const d=await r.json().catch(()=>({}));
  if(r.status===401){showAuth();throw new Error("未登录")} return {ok:r.ok,d}}
function esc(s){return String(s??"").replace(/[&<>"]/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"}[c]))}
async function init(){const {d}=await api("/api/state");needSetup=d.needSetup;
  if(d.authed)showApp();else showAuth();
  $("haLink").href="http://"+location.hostname+":8123/"}
function showAuth(){$("authView").classList.remove("hidden");$("appView").classList.add("hidden");
  $("logoutBtn").classList.add("hidden");
  $("authTitle").textContent=needSetup?"首次设置管理员密码":"登录";
  $("authBtn").textContent=needSetup?"设置密码并进入":"登录";
  $("setupWarn").classList.toggle("hidden",!needSetup);
  $("confirmWrap").classList.toggle("hidden",!needSetup)}
function showApp(){$("authView").classList.add("hidden");$("appView").classList.remove("hidden");
  $("logoutBtn").classList.remove("hidden");loadStatus();loadNetwork();loadRouter();loadDocker();loadMirrors()}
async function doAuth(){const body={Password:$("pw").value,Confirm:$("pw2").value};
  const {ok,d}=await api(needSetup?"/api/setup":"/api/login",
   {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
  if(ok){needSetup=false;showApp()}else $("authMsg").textContent=d.error||"失败"}
async function logout(){await api("/api/logout",{method:"POST"});location.reload()}
$("pw").addEventListener("keydown",e=>{if(e.key==="Enter")doAuth()});
document.querySelectorAll("#tabs button").forEach(b=>b.onclick=()=>{
  document.querySelectorAll("#tabs button").forEach(x=>x.classList.toggle("on",x===b));
  ["overview","network","docker","haversion","logs","mirrors","markers","ota","addons","apcenter","advanced","system"].forEach(t=>
    $("tab-"+t).classList.toggle("hidden",t!==b.dataset.t));
  if(b.dataset.t==="logs")loadLogs();if(b.dataset.t==="overview")loadStatus();
  if(b.dataset.t==="network"){loadNetwork();loadRouter()}if(b.dataset.t==="docker")loadDocker();
  if(b.dataset.t==="markers")loadMarkers();
  if(b.dataset.t==="haversion"){loadHAVersions();loadBackups();pollJob()}
  if(b.dataset.t==="mirrors")loadScan();
  if(b.dataset.t==="addons")loadAddons();
  if(b.dataset.t==="apcenter")loadAPCenter();
  if(b.dataset.t==="advanced"){loadBluetooth();loadDoH();loadProxy()}
  if(b.dataset.t==="system"){loadTTYD();loadBootCheck()}});
function fmtUptime(s){const d=Math.floor(s/86400),h=Math.floor(s%86400/3600),m=Math.floor(s%3600/60);
  return (d?d+" 天 ":"")+h+" 小时 "+m+" 分"}
async function loadStatus(){const {d}=await api("/api/status");
  $("hdrSub").textContent=(d.os||"")+" · "+(d.hostname||"")+" · 仅限局域网使用";
  const temp=d.temps&&d.temps.length?Math.max(...d.temps.map(t=>t.c)).toFixed(1):"—";
  const cards=[
   ["CPU",d.cpuPercent.toFixed(0)+'<span class="unit"> %</span>',d.cpuPercent,"负载 "+(d.loadavg||[]).join(" / ")],
   ["内存",d.memPercent.toFixed(0)+'<span class="unit"> %</span>',d.memPercent,d.memUsed+" / "+d.memTotal],
   ["温度",temp+'<span class="unit"> °C</span>',null,(d.temps||[]).map(t=>esc(t.name)+" "+t.c.toFixed(1)+"°C").join(" · ")],
   ["运行时长",'<span style="font-size:20px">'+fmtUptime(d.uptimeSec)+"</span>",null,"内核 "+esc(d.kernel)],
   ["Home Assistant",d.haReachable?'<span class="tag ok">可达</span>':'<span class="tag bad">未就绪</span>',null,"8123 端口探测"],
   ["系统版本",'<span style="font-size:20px">'+esc(d.version)+"</span>",null,esc(d.variant||"")]];
  $("statGrid").innerHTML=cards.map(c=>'<div class="card"><h3>'+c[0]+'</h3><div class="big">'+c[1]+
    "</div>"+(c[2]!=null?'<div class="bar"><i style="width:'+Math.min(100,c[2])+'%"></i></div>':"")+
    '<p class="muted">'+c[3]+"</p></div>").join("");
  $("diskTbl").innerHTML="<tr><th>挂载点</th><th>已用</th><th>总量</th><th>可用</th><th>使用率</th></tr>"+
    (d.disks||[]).filter(Boolean).map(x=>"<tr><td>"+esc(x.path)+"</td><td>"+x.used+"</td><td>"+x.total+
    "</td><td>"+x.free+"</td><td>"+x.percent.toFixed(0)+"%</td></tr>").join("")}
async function loadNetwork(){const {d}=await api("/api/network");
  $("ifaceTbl").innerHTML="<tr><th>网口</th><th>状态</th><th>速率</th><th>IP</th><th>MAC</th><th>接收</th><th>发送</th></tr>"+
   (d.interfaces||[]).map(i=>"<tr><td>"+esc(i.name)+'</td><td><span class="tag '+(i.state==="up"?"ok":"bad")+'">'+
    esc(i.state)+"</span></td><td>"+(i.speed&&i.speed!=="-1"?esc(i.speed)+" Mb/s":"—")+"</td><td>"+
    (i.ips||[]).map(esc).join("<br>")+"</td><td>"+esc(i.mac)+"</td><td>"+i.rx+"</td><td>"+i.tx+"</td></tr>").join("");
  $("gwLine").textContent="默认网关: "+(d.gateway||"无");
  $("leaseTbl").innerHTML="<tr><th>IP</th><th>主机名</th><th>MAC</th></tr>"+
   ((d.leases||[]).length?d.leases.map(l=>"<tr><td>"+esc(l.ip)+"</td><td>"+esc(l.name)+"</td><td>"+esc(l.mac)+"</td></tr>").join("")
    :'<tr><td colspan="3" class="muted">暂无租约</td></tr>')}
async function loadDocker(){const {d}=await api("/api/docker");
  $("dockerMeta").textContent="Docker "+(d.dockerVersion||"?")+" · Supervisor 服务: "+(d.supervisorUnit||"?")+(d.error?" · "+d.error:"");
  $("contTbl").innerHTML="<tr><th>容器</th><th>镜像</th><th>状态</th><th>操作</th></tr>"+
   (d.containers||[]).map(c=>{const n=esc(c.Names);return "<tr><td>"+n+"</td><td>"+esc(c.Image)+'</td><td><span class="tag '+
    (String(c.State)==="running"?"ok":"bad")+'">'+esc(c.Status)+'</span></td><td>'+
    '<button class="btn ghost" onclick="contAct(\''+n+'\',\'start\')">启动</button> '+
    '<button class="btn ghost" onclick="contAct(\''+n+'\',\'stop\')">停止</button> '+
    '<button class="btn ghost" onclick="contAct(\''+n+'\',\'restart\')">重启</button> '+
    '<button class="btn ghost" onclick="contAct(\''+n+'\',\'logs\')">日志</button> '+
    '<button class="btn ghost" onclick="contAct(\''+n+'\',\'stats\')">资源</button></td></tr>"}).join("")}
async function contAct(name,action){
  let confirm2=false;
  if(["start","stop","restart"].includes(action)){
    if(!confirm("确认对容器 "+name+" 执行 "+action+"？"))return;
    if(/supervisor|homeassistant|hassio_/i.test(name)&&action!=="start"){
      if(!confirm("危险：这是 Supervisor/HA 核心容器，"+action+" 会导致 HA 中断。再次确认？"))return;
      confirm2=true}}
  const {ok,d}=await api("/api/container",{method:"POST",headers:{"Content-Type":"application/json"},
   body:JSON.stringify({name,action,password:$("contPw").value,confirm:confirm2,lines:200})});
  if(action==="logs"||action==="stats"){$("contLog").classList.remove("hidden");
    $("contLog").textContent=d.log||d.stats||d.error||"(空)"}
  else{$("contMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadDocker()}}
async function loadAddons(){const {ok,d}=await api("/api/addons");
  if(!ok){$("addonMeta").textContent=d.error||"加载失败";return}
  $("addonMeta").textContent="共 "+(d.addons||[]).length+" 个已装加载项";
  $("addonTbl").innerHTML="<tr><th>加载项</th><th>当前版本</th><th>最新版本</th><th>状态</th><th>操作</th></tr>"+
   (d.addons||[]).map(a=>"<tr><td>"+esc(a.name||a.slug)+"<br><span class=muted>"+esc(a.slug)+"</span></td><td>"+esc(a.version)+"</td><td>"+
    esc(a.version_latest||"—")+"</td><td>"+esc(a.state||"")+(a.update_available?' <span class="tag bad">有更新</span>':"")+"</td><td>"+
    (a.update_available?'<button class="btn" onclick="addonUpdate(\''+esc(a.slug)+'\')">更新</button>':"—")+"</td></tr>").join("")}
async function addonUpdate(slug){if(!confirm("更新加载项 "+slug+"？更新期间该加载项会重启。"))return;
  if(!confirm("再次确认更新 "+slug+"？"))return;
  $("addonMsg").textContent="更新中…";
  const {ok,d}=await api("/api/addons/update",{method:"POST",headers:{"Content-Type":"application/json"},
   body:JSON.stringify({slug,password:$("addonPw").value,confirm:true})});
  $("addonMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadAddons()}
async function loadBluetooth(){const {d}=await api("/api/bluetooth");
  $("btMeta").textContent=d.note+" bluetooth 服务: "+(d.bluetoothUnit||"?")+(d.usbBluetooth?" · USB: "+d.usbBluetooth:"");
  $("btTbl").innerHTML="<tr><th>适配器</th><th>地址</th></tr>"+
   ((d.adapters||[]).length?d.adapters.map(a=>"<tr><td>"+esc(a.name)+"</td><td>"+esc(a.address)+"</td></tr>").join("")
    :'<tr><td colspan="2" class="muted">未检测到蓝牙适配器（无板载；插 USB 蓝牙适配器后刷新）</td></tr>')}
async function loadDoH(){const {d}=await api("/api/doh");$("dohNote").textContent=d.note;
  $("dohOn").value=d.config.enabled?"on":"off";$("dohProv").value=d.config.provider}
async function saveDoH(){const {ok,d}=await api("/api/doh",{method:"POST",headers:{"Content-Type":"application/json"},
  body:JSON.stringify({enabled:$("dohOn").value==="on",provider:$("dohProv").value,password:$("dohPw").value})});
  $("dohMsg").textContent=ok?d.message:(d.error||"失败")}
async function loadProxy(){const {d}=await api("/api/proxy");$("proxyNote").textContent=d.note;
  $("proxyOn").value=d.config.enabled?"on":"off";$("proxyUrl").value=d.config.url||"";$("proxyNo").value=d.config.noProxy||""}
async function saveProxy(){const {ok,d}=await api("/api/proxy",{method:"POST",headers:{"Content-Type":"application/json"},
  body:JSON.stringify({enabled:$("proxyOn").value==="on",url:$("proxyUrl").value.trim(),noProxy:$("proxyNo").value.trim(),password:$("proxyPw").value})});
  $("proxyMsg").textContent=ok?d.message:(d.error||"失败")}
async function loadAPCenter(){const {d}=await api("/api/apcenter");$("apBoundary").textContent=d.boundary;
  $("apDiscTbl").innerHTML="<tr><th>IP</th><th>主机名</th><th>MAC</th><th>来源</th><th></th></tr>"+
   ((d.discovered||[]).length?d.discovered.map(x=>"<tr><td>"+esc(x.ip)+"</td><td>"+esc(x.name)+(x.likelyAP?' <span class="tag ok">疑似AP</span>':"")+"</td><td>"+esc(x.mac)+"</td><td>"+esc(x.source)+'</td><td><a target="_blank" href="http://'+esc(x.ip)+'/">管理页</a></td></tr>').join("")
    :'<tr><td colspan="5" class="muted">暂无发现（等 AP 拿到 DHCP 租约后刷新）</td></tr>');
  $("apTbl").innerHTML="<tr><th>名称</th><th>IP</th><th>备注</th><th></th></tr>"+
   ((d.aps||[]).length?d.aps.map(a=>"<tr><td>"+esc(a.name)+"</td><td>"+esc(a.ip)+"</td><td>"+esc(a.note)+'</td><td><a target="_blank" href="http://'+esc(a.ip)+'/">管理页</a> <button class="btn ghost" onclick="apRemove(\''+esc(a.ip)+'\')">删除</button></td></tr>').join("")
    :'<tr><td colspan="4" class="muted">未登记</td></tr>');
  const p=d.profile;$("wifiSsid").value=p.ssid||"";$("wifiEnc").value=p.encryption||"wpa2wpa3";
  $("wifiBand").value=p.band||"dual";$("wifiCh").value=p.channel||"";
  $("wifiCh24").value=p.ch24||"";$("wifiPow24").value=p.pow24||"";$("wifiBw24").value=p.bw24||"";
  $("wifiCh5").value=p.ch5||"";$("wifiPow5").value=p.pow5||"";$("wifiBw5").value=p.bw5||"";
  $("wifiGuestSsid").value=p.guestEnabled?(p.guestSsid||""):"";
  $("wifiIotSsid").value=p.iotEnabled?(p.iotSsid||""):"";
  $("wifiIotWin").value=p.iotPairingWindow||15;
  loadAPCenterV2()}
async function loadAPCenterV2(){const {d}=await api("/api/apcenter/v2");
  $("apGroupTbl").innerHTML="<tr><th>分组</th><th>模板SSID</th><th>备注</th><th></th></tr>"+
   ((d.groups||[]).length?d.groups.map(g=>"<tr><td>"+esc(g.name)+"</td><td>"+esc(g.profile.ssid)+"</td><td>"+esc(g.note)+
    '</td><td><button class="btn ghost" onclick="grpRemove(\''+esc(g.name)+'\')">删除</button></td></tr>').join("")
    :'<tr><td colspan="4" class="muted">未建分组（默认分组）</td></tr>');
  $("termTbl").innerHTML="<tr><th>IP</th><th>主机名</th><th>MAC</th><th>在线</th><th>备注</th><th></th></tr>"+
   ((d.terminals||[]).length?d.terminals.map(t=>"<tr><td>"+esc(t.ip)+"</td><td>"+esc(t.name)+"</td><td>"+esc(t.mac)+
    "</td><td>"+(t.online?"在线":"-")+"</td><td>"+esc(t.note)+
    '</td><td><button class="btn ghost" onclick="termNote(\''+esc(t.mac)+'\')">备注</button></td></tr>').join("")
    :'<tr><td colspan="6" class="muted">暂无终端</td></tr>');
  $("fwTbl").innerHTML="<tr><th>型号</th><th>版本</th><th>文件</th><th>登记时间</th><th></th></tr>"+
   ((d.firmware||[]).length?d.firmware.map(f=>"<tr><td>"+esc(f.model)+"</td><td>"+esc(f.version)+"</td><td>"+esc(f.file)+
    "</td><td>"+esc(f.addedAt)+'</td><td><button class="btn ghost" onclick="fwRemove(\''+esc(f.model)+'\',\''+esc(f.version)+'\')">删除</button></td></tr>').join("")
    :'<tr><td colspan="5" class="muted">未登记</td></tr>');
  const pt=d.poeTemp||{};$("poeNote").textContent=pt.poeNote||"";
  $("poeTbl").innerHTML="<tr><th>项</th><th>值</th></tr>"+
   (pt.temperatures||[]).map(t=>"<tr><td>温度 "+esc(t.zone)+"</td><td>"+t.celsius.toFixed(1)+"°C</td></tr>").join("")+
   (pt.fans||[]).map(f=>"<tr><td>风扇 "+esc(f.hwmon)+"</td><td>"+esc(f.rpm)+" rpm</td></tr>").join("")+
   (pt.ports||[]).map(p=>"<tr><td>网口 "+esc(p.name)+"</td><td>carrier="+esc(p.carrier)+" speed="+esc(p.speed)+"</td></tr>").join("")}
async function apV2Post(body){const {ok,d}=await api("/api/apcenter/v2",{method:"POST",headers:{"Content-Type":"application/json"},
  body:JSON.stringify({...body,password:$("apPw").value})});
  $("apMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadAPCenter()}
function grpSave(){apV2Post({action:"save-group",group:{name:$("grpName").value.trim(),
  profile:{ssid:$("grpSsid").value,password:$("grpPw").value,encryption:"wpa2wpa3",band:"dual"}}})}
function grpRemove(n){if(confirm("删除分组 "+n+"？组内 AP 回默认分组"))apV2Post({action:"remove-group",group:{name:n}})}
function termNote(mac){const n=prompt("终端备注（清空删除）");if(n!==null)apV2Post({action:"terminal-note",mac,note:n})}
function fwAdd(){apV2Post({action:"add-firmware",firmware:{model:$("fwModel").value,version:$("fwVer").value,
  file:$("fwFile").value,sha256:$("fwSha").value.trim()}})}
function fwRemove(m,v){if(confirm("删除固件登记 "+m+" "+v+"？"))apV2Post({action:"remove-firmware",firmware:{model:m,version:v}})}
async function runDiag(){$("diagTbl").innerHTML='<tr><td class="muted">诊断中…</td></tr>';
  const {d}=await api("/api/netdiag");$("diagNote").textContent=d.note||"";
  $("diagTbl").innerHTML="<tr><th>级别</th><th>项</th><th>详情</th></tr>"+
   (d.items||[]).map(i=>"<tr><td>"+esc(i.level)+"</td><td>"+esc(i.name)+"</td><td>"+esc(i.detail)+"</td></tr>").join("")}
async function apPost(body){const {ok,d}=await api("/api/apcenter",{method:"POST",headers:{"Content-Type":"application/json"},
  body:JSON.stringify({...body,password:$("apPw").value})});
  $("apMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadAPCenter()}
function apAdd(){apPost({action:"add-ap",ap:{name:$("apName").value,ip:$("apIP").value.trim(),note:$("apNote").value}})}
function apRemove(ip){if(confirm("删除登记 AP "+ip+"？"))apPost({action:"remove-ap",ap:{ip}})}
function wifiSave(){apPost({action:"save-profile",profile:{ssid:$("wifiSsid").value,password:$("wifiPw").value,
  encryption:$("wifiEnc").value,band:$("wifiBand").value,channel:$("wifiCh").value,hidden:false,
  ch24:$("wifiCh24").value,pow24:$("wifiPow24").value,bw24:$("wifiBw24").value,
  ch5:$("wifiCh5").value,pow5:$("wifiPow5").value,bw5:$("wifiBw5").value,
  guestEnabled:$("wifiGuestSsid").value.trim()!=="",guestSsid:$("wifiGuestSsid").value,
  guestPassword:$("wifiGuestPw").value,guestEncryption:"wpa2wpa3",guestHidden:false,
  iotEnabled:$("wifiIotSsid").value.trim()!=="",iotSsid:$("wifiIotSsid").value,
  iotPassword:$("wifiIotPw").value,iotEncryption:"wpa2",iotHidden:true,
  iotPairingWindow:parseInt($("wifiIotWin").value)||15}})}
async function wifiExport(){const r=await fetch("/api/apcenter/export",{method:"POST",headers:{"Content-Type":"application/json"},
  body:JSON.stringify({password:$("apPw").value})});
  if(!r.ok){$("apMsg").textContent="导出失败（密码？）";return}
  const b=await r.blob();const a=document.createElement("a");a.href=URL.createObjectURL(b);
  a.download="seed-ac3-wifi-profile.json";a.click()}
async function loadLogs(){$("logPre").textContent="加载中…";
  const {d}=await api("/api/logs?unit="+$("logUnit").value+"&lines=300");
  $("logPre").textContent=d.log||d.error||"(空)";$("logPre").scrollTop=$("logPre").scrollHeight}
async function loadMirrors(){const {d}=await api("/api/mirrors");const c=d.current;
  $("mProfile").value=c.profile;$("mCustom").classList.toggle("hidden",c.profile!=="custom");
  $("mDocker").value=(c.dockerMirrors||[]).join("\n");$("mGhcr").value=c.ghcr||"";
  $("mQuay").value=c.quay||"";$("mGcr").value=c.gcr||"";
  $("mCurrent").textContent="当前: "+c.profile+" · Docker Hub: "+((c.dockerMirrors||[]).join(", ")||"官方")+
    " · ghcr: "+(c.ghcr||"官方")}
$("mProfile").onchange=e=>$("mCustom").classList.toggle("hidden",e.target.value!=="custom");
async function saveMirrors(apply){
  if(apply==="now"&&!confirm("立即应用将重启 Docker 与 Supervisor，HA 会短暂中断。确认？"))return;
  const body={profile:$("mProfile").value,
    dockerMirrors:$("mDocker").value.split("\n").map(s=>s.trim()).filter(Boolean),
    ghcr:$("mGhcr").value.trim(),quay:$("mQuay").value.trim(),gcr:$("mGcr").value.trim(),
    apply,password:$("mPw").value};
  $("mMsg").textContent="处理中…";
  const {ok,d}=await api("/api/mirrors",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
  $("mMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadMirrors()}
async function loadMarkers(){const {d}=await api("/api/markers");const m=d.markers;
  document.documentElement.lang=m.lang||"zh-CN";
  $("mkPath").textContent="文件: "+d.path+"（来源: "+(m.source==="file"?"标记文件":"安全默认，文件缺失")+"）";
  $("mkWarn").textContent=(m.warnings||[]).join("；");
  $("mkZone").value=m.zone;$("mkMirrors").value=m.mirrors;$("mkDefinst").value=m.definst;
  $("mkLang").value=m.lang;$("mkProxy").value=m.githubProxy||"";$("mkAutoscan").value=m.autoscan||"off";
  $("mkPort80").value=m.port80||"off";$("mkRouterConfig").value=m.routerConfig||"panel";
  const rsel=new Set(m.addonRepos||[]);
  $("mkRepos").innerHTML=(d.repoCatalog||[]).map(c=>
    '<label style="display:block;margin:4px 0"><input type="checkbox" class="mkRepo" value="'+esc(c.id)+
    '" style="width:auto;margin:0 6px 0 0"'+(rsel.has(c.id)?" checked":"")+">"+esc(c.name)+
    ' <span class="muted">'+esc(c.source)+"</span></label>").join("");
  const sel=new Set(m.definstItems||[]);
  $("mkItems").innerHTML=(d.catalog||[]).map(c=>
    '<label style="display:block;margin:4px 0"><input type="checkbox" class="mkItem" value="'+esc(c.id)+
    '" style="width:auto;margin:0 6px 0 0"'+(sel.has(c.id)?" checked":"")+">"+esc(c.name)+
    ' <span class="muted">'+esc(c.source)+"</span></label>").join("");
  const s=d.definst||{};
  $("dfState").textContent="状态: "+(s.status||"pending")+(s.note?" · "+s.note:"")+
    (s.finishedAt?" · 完成于 "+s.finishedAt:"");
  const items=s.items||{};
  const repos=s.repos||{};
  const rowOf=(name,r)=>"<tr><td>"+esc(name)+'</td><td><span class="tag '+
    (r&&(r.status==="installed"||r.status==="exists")?"ok":r?"bad":"")+'">'+
    esc(r?r.status:"未执行")+"</span></td><td>"+esc(r?r.detail||"":"")+"</td></tr>";
  $("dfTbl").innerHTML="<tr><th>项目</th><th>结果</th><th>说明</th></tr>"+
   (d.catalog||[]).map(c=>rowOf(c.name,items[c.id])).join("")+
   (d.repoCatalog||[]).map(c=>rowOf("加载项仓库："+c.name,repos[c.id])).join("")}
async function saveMarkers(){
  const body={zone:$("mkZone").value,mirrors:$("mkMirrors").value,definst:$("mkDefinst").value,
    definstItems:[...document.querySelectorAll(".mkItem:checked")].map(x=>x.value),
    lang:$("mkLang").value,githubProxy:$("mkProxy").value.trim(),autoscan:$("mkAutoscan").value,
    port80:$("mkPort80").value,routerConfig:$("mkRouterConfig").value,
    addonRepos:[...document.querySelectorAll(".mkRepo:checked")].map(x=>x.value),
    password:$("mkPw").value};
  const {ok,d}=await api("/api/markers",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify(body)});
  $("mkMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadMarkers()}
async function definstAct(action){
  if(action==="reset"&&!confirm("重置后下次开机将按标记重新执行自动装（已装的会跳过）。确认？"))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/definst",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({action,password:pw})});
  $("dfMsg").textContent=ok?d.message:(d.error||"失败");
  if(ok)setTimeout(loadMarkers,3000)}
async function act(action,tip){if(!confirm(tip))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/action",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({action,password:pw})});
  alert(ok?d.message:(d.error||"失败"))}
async function otaUpload(){const f=$("otaFile").files[0];if(!f){alert("先选择 .raucb 文件");return}
  const fd=new FormData();fd.append("bundle",f);fd.append("password",$("otaPw").value);
  $("otaLog").classList.remove("hidden");$("otaLog").textContent="上传中（大文件请耐心等待）…";
  const {ok,d}=await api("/api/ota/upload",{method:"POST",body:fd});
  if(ok){otaName=d.file;$("otaLog").textContent="已上传 "+d.file+" ("+d.size+")\n"+(d.info||d.infoError||"");
    $("otaInstallBtn").classList.remove("hidden")}
  else $("otaLog").textContent=d.error||"上传失败"}
async function otaInstall(){if(!confirm("确认安装升级包 "+otaName+"？安装到备用分区，重启后切换。"))return;
  $("otaLog").textContent="安装中，请勿断电…";
  const {ok,d}=await api("/api/ota/install",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({file:otaName,password:$("otaPw").value})});
  $("otaLog").textContent=(d.message||"")+"\n"+(d.log||"")+(d.error?"\n"+d.error:"")}
async function changePw(){const {ok,d}=await api("/api/password",{method:"POST",
  headers:{"Content-Type":"application/json"},
  body:JSON.stringify({Old:$("oldPw").value,New:$("newPw").value,Confirm:$("newPw2").value})});
  $("pwMsg").textContent=ok?d.message:(d.error||"失败")}
let jobTimer=null;
async function pollJob(){const {d}=await api("/api/ha/job");const j=d.job;
  if(!j){$("jobMeta").textContent="无任务";return}
  $("jobMeta").textContent=j.kind+" · "+j.stage+" · 状态 "+j.status+" · 开始 "+j.startedAt+(j.finishedAt?" · 结束 "+j.finishedAt:"")+(j.error?" · "+j.error:"");
  $("jobLog").classList.remove("hidden");$("jobLog").textContent=(j.log||[]).join("\n");
  if(j.status==="running"){clearTimeout(jobTimer);jobTimer=setTimeout(pollJob,3000)}
  else{loadHAVersions();loadBackups()}}
async function loadHAVersions(){const {d}=await api("/api/ha/versions");
  if(!d.supervisorReachable){$("haVerMeta").textContent="Supervisor 不可达: "+(d.error||"");$("haVerTbl").innerHTML="";return}
  $("haVerMeta").textContent="经 Supervisor 本地 socket 读取";
  const row=(n,v)=>"<tr><td>"+n+"</td><td>"+esc(v.version||"?")+"</td><td>"+esc(v.versionLatest||"—")+"</td><td>"+
    (v.updateAvailable?'<span class="tag bad">有更新</span>':'<span class="tag ok">已最新</span>')+"</td></tr>";
  $("haVerTbl").innerHTML="<tr><th>组件</th><th>当前</th><th>最新</th><th>状态</th></tr>"+
    row("Home Assistant Core",d.core||{})+row("Supervisor",d.supervisor||{})+row("HAOS 系统",d.os||{});
  const rb=d.rollback;
  $("rollbackInfo").textContent=rb?("回滚点: Core "+rb.fromVersion+" → "+rb.toVersion+"，备份 "+(rb.backupSlug||"无")+"（"+rb.at+"，"+rb.status+"）"):"尚无回滚记录（通过面板升级 Core 后自动记录）";
  $("rollbackBtn").disabled=!rb}
async function coreUpdate(){const v=$("coreVer").value.trim()||"latest";
  if(!confirm("确认把 Core 切换到 "+v+"？将先按选择备份，期间 HA 重启。"))return;
  const {ok,d}=await api("/api/ha/core-update",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({version:v,backup:$("coreBackup").value,password:$("haPw").value})});
  alert(ok?d.message:(d.error||"失败"));pollJob()}
async function supUpdate(){if(!confirm("确认更新 Supervisor 到最新？"))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/ha/supervisor-update",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({version:"latest",password:pw})});
  alert(ok?d.message:(d.error||"失败"));pollJob()}
async function haRollback(){if(!confirm("确认一键回滚？将恢复升级前备份并把 Core 切回旧版本，HA 会重启。"))return;
  const {ok,d}=await api("/api/ha/rollback",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({password:$("haPw").value})});
  alert(ok?d.message:(d.error||"失败"));pollJob()}
async function loadBackups(){const {ok,d}=await api("/api/ha/backups");
  if(!ok){$("bkMsg").textContent=d.error||"读取备份失败";return}
  const bs=d.backups||[];
  $("bkTbl").innerHTML="<tr><th>名称</th><th>日期</th><th>类型</th><th>大小</th><th>slug</th><th>操作</th></tr>"+
   (bs.length?bs.map(b=>"<tr><td>"+esc(b.name)+"</td><td>"+esc(b.date)+"</td><td>"+esc(b.type||"")+"</td><td>"+
     (b.size?esc(b.size)+" MB":"—")+"</td><td>"+esc(b.slug)+"</td><td>"+
     '<a href="/api/ha/backups/download?slug='+encodeURIComponent(b.slug)+'">下载</a> '+
     '<a href="#" onclick="backupRestore(\''+esc(b.slug)+'\',\''+esc(b.type||"full")+'\');return false">恢复</a> '+
     '<a href="#" onclick="backupDelete(\''+esc(b.slug)+'\');return false">删除</a></td></tr>').join("")
    :'<tr><td colspan="6" class="muted">暂无备份</td></tr>')}
async function backupCreate(){const {ok,d}=await api("/api/ha/backups",{method:"POST",
  headers:{"Content-Type":"application/json"},
  body:JSON.stringify({name:$("bkName").value.trim(),type:$("bkType").value,password:$("haPw").value})});
  $("bkMsg").textContent=ok?d.message:(d.error||"失败");pollJob()}
async function backupRestore(slug,type){
  if(!confirm("确认恢复备份 "+slug+"？当前 HA 配置将被覆盖，HA 会重启。"))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/ha/backups/restore",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({slug:slug,type:type==="partial"?"partial":"full",password:pw})});
  alert(ok?d.message:(d.error||"失败"));pollJob()}
async function backupDelete(slug){if(!confirm("确认删除备份 "+slug+"？不可恢复。"))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/ha/backups/delete",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({slug:slug,password:pw})});
  alert(ok?d.message:(d.error||"失败"));loadBackups()}
async function scanMirrors(apply){let pw="";
  if(apply){pw=prompt("应用重排需管理员密码:");if(pw===null)return}
  $("scanMsg").textContent="测速中…";
  const {ok,d}=await api("/api/mirrors/scan",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({apply:apply,password:pw})});
  if(!ok){$("scanMsg").textContent=d.error||"失败";return}
  renderScan(d.scan);if(apply)loadMirrors()}
async function loadScan(){const {d}=await api("/api/mirrors/scan");if(d.scan)renderScan(d.scan)}
function renderScan(sc){if(!sc)return;
  let html="<tr><th>组</th><th>镜像站</th><th>延迟</th></tr>";
  for(const g of ["docker","ghcr","quay","gcr"]){(sc.groups[g]||[]).forEach((p,i)=>{
    html+="<tr><td>"+(i===0?g:"")+"</td><td>"+esc(p.url)+"</td><td>"+
      (p.ms<0?'<span class="tag bad">不可达</span>':p.ms+" ms")+"</td></tr>"})}
  $("scanTbl").innerHTML=html;
  $("scanMsg").textContent="测速于 "+sc.at+(sc.note?" · "+sc.note:"")}
async function otaCheck(){$("otaCheckMsg").textContent="查询中…";
  const {ok,d}=await api("/api/ota/check");
  if(!ok){$("otaCheckMsg").textContent=d.error||"查询失败";return}
  $("otaCheckMsg").textContent="当前 "+d.current+" · 最新 "+d.latest.version+"（"+d.latest.asset+"）"+
    (d.updateAvailable?" · 有新版本可下载":" · 已是最新");
  $("otaDlBtn").classList.toggle("hidden",!d.updateAvailable)}
async function otaDownload(){const pw=$("otaPw").value;
  if(!pw){alert("先在上方填管理员密码");return}
  const {ok,d}=await api("/api/ota/download",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({password:pw})});
  $("otaCheckMsg").textContent=ok?"下载已开始，进度见 HA 版本页任务区；完成后在上方确认安装":(d.error||"失败");
  if(ok){otaName="";pollJob()}}
async function loadTTYD(){const {d}=await api("/api/ttyd");
  $("ttydMeta").textContent=d.installed?("状态: "+(d.enabled?"已开启（7681）":"已关闭")):"镜像未包含 ttyd"}
async function ttydAct(action){
  if(action==="enable"&&!confirm("开启网页终端？这是 root shell，仅限局域网，用完请关闭。"))return;
  const pw=prompt("请输入管理员密码确认:");if(pw===null)return;
  const {ok,d}=await api("/api/ttyd",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({action:action,password:pw})});
  $("ttydMsg").textContent=ok?(d.message+(d.password?" 用户名 "+d.user+" 口令 "+d.password+" 地址 http://"+location.hostname+":7681/":"")):(d.error||"失败");
  loadTTYD()}
async function loadBootCheck(){const {d}=await api("/api/bootcheck");
  $("bootMeta").textContent="自检于 "+d.at+" · 总体 "+(d.ok?"正常":"有异常项");
  $("bootTbl").innerHTML="<tr><th>项目</th><th>状态</th><th>详情</th></tr>"+
   (d.items||[]).map(i=>"<tr><td>"+esc(i.name)+'</td><td><span class="tag '+(i.ok?"ok":"bad")+'">'+
    (i.ok?"正常":"异常")+"</span></td><td>"+esc(i.detail)+"</td></tr>").join("")}
async function loadRouter(){const {d}=await api("/api/router");const c=d.config;
  $("rcLanIP").value=c.lanIP;$("rcPrefix").value=c.prefixLen;
  $("rcDhcpStart").value=c.dhcpStart;$("rcDhcpEnd").value=c.dhcpEnd;$("rcLease").value=c.leaseHours;
  $("rcWanMode").value=c.wanMode;$("rcPppoeUser").value=c.pppoeUser||"";
  $("rcPppoePass").value="";$("rcPppoePass").placeholder=c.pppoePasswordSet?"已设置，留空不改":"未设置";
  $("rcPppoeWrap").classList.toggle("hidden",c.wanMode!=="pppoe");
  $("rcDns").value=(c.dnsUpstream||[]).join(", ");
  $("rcPrevBtn").disabled=!d.hasPrev;
  $("rcMeta").textContent="当前保存配置: "+c.lanIP+"/"+c.prefixLen+"（网段 "+c.network+"）· WAN "+
    (c.wanMode==="pppoe"?"PPPoE":"DHCP")+" · 来源 "+(d.source==="file"?"面板保存":"出厂默认")+
    (d.hasPrev?" · 上一份: "+d.prev.lanIP+"/"+d.prev.prefixLen:" · 无上一份备份")+
    (d.markerOverride?" · 注意：boot 标记 router_config=factory，开机将强制出厂网段，面板配置暂不生效":"")}
$("rcWanMode").onchange=e=>$("rcPppoeWrap").classList.toggle("hidden",e.target.value!=="pppoe");
async function saveRouter(){
  const lan=$("rcLanIP").value.trim();
  if(!confirm("确认保存路由配置？重启后生效，届时请用新地址访问：面板 http://"+lan+":8124/ ，HA http://"+lan+":8123/ 。当前连接的设备需重连/续租。上一份配置会自动备份。"))return;
  const body={lanIP:lan,prefixLen:parseInt($("rcPrefix").value,10),
    dhcpStart:$("rcDhcpStart").value.trim(),dhcpEnd:$("rcDhcpEnd").value.trim(),
    leaseHours:parseInt($("rcLease").value,10),wanMode:$("rcWanMode").value,
    pppoeUser:$("rcPppoeUser").value.trim(),pppoePassword:$("rcPppoePass").value,
    dnsUpstream:$("rcDns").value.split(",").map(x=>x.trim()).filter(Boolean),
    password:$("rcPw").value};
  $("rcMsg").textContent="保存中…";
  const {ok,d}=await api("/api/router",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
  $("rcMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadRouter()}
async function rollbackRouter(target){
  if(!confirm(target==="prev"?"确认恢复上一份路由配置？重启后生效，届时用恢复后的网关地址访问。":"确认恢复出厂路由配置（192.168.50.1/24、DHCP .100-.200、WAN DHCP）？重启后生效。"))return;
  const pw=$("rcPw").value||prompt("请输入管理员密码确认:");if(!pw)return;
  const {ok,d}=await api("/api/router/rollback",{method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({target:target,password:pw})});
  $("rcMsg").textContent=ok?d.message:(d.error||"失败");if(ok)loadRouter()}
init();
</script></body></html>`
