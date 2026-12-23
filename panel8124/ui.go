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
  <button data-t="docker">HA 与容器</button><button data-t="logs">日志</button>
  <button data-t="mirrors">镜像源</button><button data-t="markers">标记与首装</button><button data-t="ota">系统升级</button>
  <button data-t="system">系统</button>
</nav>
<main>
<section id="tab-overview"><div class="grid" id="statGrid"></div>
  <div class="card mt"><h3>磁盘</h3><table id="diskTbl"></table></div></section>

<section id="tab-network" class="hidden">
  <div class="card"><h3>网口</h3><div style="overflow:auto"><table id="ifaceTbl"></table></div>
  <p class="muted" id="gwLine"></p></div>
  <div class="card mt"><h3>DHCP 租约（LAN 客户端）</h3><table id="leaseTbl"></table></div>
</section>

<section id="tab-docker" class="hidden">
  <div class="card"><h3>Supervisor / Docker</h3><p id="dockerMeta" class="muted"></p>
  <div style="overflow:auto"><table id="contTbl"></table></div>
  <div class="row mt"><button class="btn ghost" onclick="act('restart-supervisor','重启 Supervisor？HA 会短暂中断。')">重启 Supervisor</button>
  <a class="btn" style="text-decoration:none" id="haLink" target="_blank">打开 Home Assistant (8123)</a></div></div>
</section>

<section id="tab-logs" class="hidden">
  <div class="card"><div class="row">
    <select id="logUnit" style="width:auto;margin:0">
      <option value="all">全部</option><option value="supervisor">Supervisor</option>
      <option value="docker">Docker</option><option value="network">NetworkManager</option>
      <option value="dnsmasq">dnsmasq (DHCP)</option><option value="router">路由 nftables</option>
      <option value="rauc">RAUC 升级</option><option value="panel">本面板</option>
      <option value="definst">首启自动装</option><option value="markers">Boot 标记</option></select>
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
  $("logoutBtn").classList.remove("hidden");loadStatus();loadNetwork();loadDocker();loadMirrors()}
async function doAuth(){const body={Password:$("pw").value,Confirm:$("pw2").value};
  const {ok,d}=await api(needSetup?"/api/setup":"/api/login",
   {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
  if(ok){needSetup=false;showApp()}else $("authMsg").textContent=d.error||"失败"}
async function logout(){await api("/api/logout",{method:"POST"});location.reload()}
$("pw").addEventListener("keydown",e=>{if(e.key==="Enter")doAuth()});
document.querySelectorAll("#tabs button").forEach(b=>b.onclick=()=>{
  document.querySelectorAll("#tabs button").forEach(x=>x.classList.toggle("on",x===b));
  ["overview","network","docker","logs","mirrors","markers","ota","system"].forEach(t=>
    $("tab-"+t).classList.toggle("hidden",t!==b.dataset.t));
  if(b.dataset.t==="logs")loadLogs();if(b.dataset.t==="overview")loadStatus();
  if(b.dataset.t==="network")loadNetwork();if(b.dataset.t==="docker")loadDocker();
  if(b.dataset.t==="markers")loadMarkers()});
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
  $("contTbl").innerHTML="<tr><th>容器</th><th>镜像</th><th>状态</th></tr>"+
   (d.containers||[]).map(c=>"<tr><td>"+esc(c.Names)+"</td><td>"+esc(c.Image)+'</td><td><span class="tag '+
    (String(c.State)==="running"?"ok":"bad")+'">'+esc(c.Status)+"</span></td></tr>").join("")}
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
  $("mkLang").value=m.lang;$("mkProxy").value=m.githubProxy||"";
  const sel=new Set(m.definstItems||[]);
  $("mkItems").innerHTML=(d.catalog||[]).map(c=>
    '<label style="display:block;margin:4px 0"><input type="checkbox" class="mkItem" value="'+esc(c.id)+
    '" style="width:auto;margin:0 6px 0 0"'+(sel.has(c.id)?" checked":"")+">"+esc(c.name)+
    ' <span class="muted">'+esc(c.source)+"</span></label>").join("");
  const s=d.definst||{};
  $("dfState").textContent="状态: "+(s.status||"pending")+(s.note?" · "+s.note:"")+
    (s.finishedAt?" · 完成于 "+s.finishedAt:"");
  const items=s.items||{};
  $("dfTbl").innerHTML="<tr><th>项目</th><th>结果</th><th>说明</th></tr>"+
   ((d.catalog||[]).map(c=>{const r=items[c.id];
     return "<tr><td>"+esc(c.name)+'</td><td><span class="tag '+
      (r&&(r.status==="installed"||r.status==="exists")?"ok":r?"bad":"")+'">'+
      esc(r?r.status:"未执行")+"</span></td><td>"+esc(r?r.detail||"":"")+"</td></tr>"}).join(""))}
async function saveMarkers(){
  const body={zone:$("mkZone").value,mirrors:$("mkMirrors").value,definst:$("mkDefinst").value,
    definstItems:[...document.querySelectorAll(".mkItem:checked")].map(x=>x.value),
    lang:$("mkLang").value,githubProxy:$("mkProxy").value.trim(),password:$("mkPw").value};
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
init();
</script></body></html>`
