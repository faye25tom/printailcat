package service

// legacyConsoleHTML is a pure ES5, IE8-IE11 compatible web console served at /legacy
// for Windows 7 and older browsers that do not support ES modules.
const legacyConsoleHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta http-equiv="X-UA-Compatible" content="IE=edge" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Printailcat 控制台 (兼容模式)</title>
  <style type="text/css">
    body { margin: 0; padding: 0; background: #f1f5f9; color: #0f172a; font-family: "Microsoft YaHei", "Segoe UI", Arial, sans-serif; font-size: 14px; line-height: 1.5; }
    .topbar { background: #1e293b; color: #ffffff; padding: 12px 24px; }
    .topbar-inner { max-width: 1000px; margin: 0 auto; overflow: hidden; }
    .brand { float: left; font-size: 18px; font-weight: bold; }
    .brand-sub { font-size: 12px; color: #94a3b8; font-weight: normal; margin-left: 10px; }
    .status-pill { float: right; font-size: 12px; padding: 3px 10px; border-radius: 12px; background: #334155; color: #e2e8f0; }
    .status-online { background: #065f46; color: #d1fae5; }
    .nav { background: #ffffff; border-bottom: 1px solid #cbd5e1; padding: 0 24px; }
    .nav-inner { max-width: 1000px; margin: 0 auto; }
    .tab-btn { display: inline-block; border: 0; background: transparent; padding: 12px 16px; cursor: pointer; font-size: 14px; font-weight: bold; color: #475569; border-bottom: 3px solid transparent; }
    .tab-btn-active { color: #4338ca; border-bottom: 3px solid #4338ca; }
    .wrap { max-width: 1000px; margin: 20px auto; padding: 0 24px 40px 24px; }
    .card { background: #ffffff; border: 1px solid #cbd5e1; border-radius: 6px; padding: 16px 20px; margin-bottom: 16px; }
    .card-title { font-size: 16px; font-weight: bold; margin: 0 0 10px 0; color: #0f172a; }
    .muted { color: #64748b; font-size: 12px; }
    .btn { display: inline-block; padding: 7px 14px; border: 1px solid #cbd5e1; border-radius: 4px; background: #ffffff; color: #0f172a; cursor: pointer; font-size: 13px; font-weight: bold; }
    .btn-primary { background: #4f46e5; border-color: #4f46e5; color: #ffffff; }
    .btn-danger { background: #ffffff; border-color: #fda4af; color: #be123c; }
    .btn-sm { padding: 4px 10px; font-size: 12px; }
    .btn[disabled] { opacity: 0.5; cursor: default; }
    .input { padding: 6px 10px; border: 1px solid #cbd5e1; border-radius: 4px; font-size: 13px; width: 260px; box-sizing: border-box; }
    .input-wide { width: 100%; }
    .mono { font-family: Consolas, "Courier New", monospace; }
    .pin-box { font-family: Consolas, "Courier New", monospace; font-size: 28px; font-weight: bold; letter-spacing: 6px; color: #4338ca; margin: 6px 0; }
    .err-box { background: #fff1f2; border: 1px solid #fecdd3; color: #9f1239; padding: 8px 12px; border-radius: 4px; margin-top: 8px; font-size: 12px; }
    .info-box { background: #eff6ff; border: 1px solid #bfdbfe; color: #1e40af; padding: 8px 12px; border-radius: 4px; margin-bottom: 14px; font-size: 12px; }
    .toast { position: fixed; right: 20px; bottom: 20px; background: #0f172a; color: #ffffff; padding: 10px 16px; border-radius: 4px; font-size: 13px; display: none; }
    .toast-err { background: #be123c; }
    table { width: 100%; border-collapse: collapse; margin-top: 8px; }
    th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid #e2e8f0; font-size: 13px; vertical-align: middle; }
    th { background: #f8fafc; color: #475569; font-size: 12px; }
    .badge { display: inline-block; padding: 2px 7px; border-radius: 4px; font-size: 11px; background: #e2e8f0; color: #334155; }
    .badge-ok { background: #d1fae5; color: #065f46; }
    .badge-warn { background: #fef3c7; color: #92400e; }
    .badge-err { background: #ffe4e6; color: #9f1239; }
    .row { margin-bottom: 10px; }
    .label { display: block; font-size: 12px; font-weight: bold; color: #334155; margin-bottom: 4px; }
    .panel { display: none; }
    .panel-active { display: block; }
    .qr-img { width: 140px; height: 140px; border: 1px solid #cbd5e1; padding: 4px; background: #ffffff; vertical-align: middle; }
  </style>
</head>
<body>
  <div class="topbar">
    <div class="topbar-inner">
      <div class="brand">Printailcat <span class="brand-sub">Tailcat P2P 跨网络打印 · 兼容控制台</span></div>
      <div id="top-status" class="status-pill">正在连接…</div>
    </div>
  </div>

  <div class="nav">
    <div class="nav-inner">
      <button type="button" id="tab-btn-host" class="tab-btn tab-btn-active" onclick="switchTab('host')">本机共享</button>
      <button type="button" id="tab-btn-remote" class="tab-btn" onclick="switchTab('remote')">远端打印机</button>
      <button type="button" id="tab-btn-jobs" class="tab-btn" onclick="switchTab('jobs')">打印任务</button>
      <button type="button" id="tab-btn-settings" class="tab-btn" onclick="switchTab('settings')">系统设置</button>
    </div>
  </div>

  <div class="wrap">
    <div class="info-box">
      <strong>后台运行提示：</strong>配置好打印机或生成配对码后，可以直接关闭此浏览器窗口，Printailcat 会在屏幕右下角<strong>系统托盘</strong>持续后台运行并响应打印请求。随时单击或双击托盘图标可重新打开此控制台，右键托盘图标可选择退出。
    </div>

    <!-- HOST TAB -->
    <div id="panel-host" class="panel panel-active">
      <div class="card">
        <div class="card-title">本机共享服务与节点地址</div>
        <div id="host-status-box" class="muted">正在加载…</div>
      </div>

      <div class="card">
        <div class="card-title">P2P 安全配对窗口</div>
        <div id="pairing-box" class="muted">正在加载…</div>
      </div>

      <div class="card">
        <div style="overflow:hidden; margin-bottom:8px;">
          <div class="card-title" style="float:left; margin:0;">可共享的本地与局域网打印机</div>
          <button type="button" class="btn btn-sm" style="float:right;" onclick="refreshPrinters()">重新扫描打印机</button>
        </div>
        <div id="local-printers-box" class="muted">正在扫描…</div>

        <hr style="border:0; border-top:1px solid #e2e8f0; margin:16px 0;" />
        <div style="font-weight:bold; margin-bottom:8px;">手动添加局域网打印机</div>
        <form onsubmit="return submitManualPrinter(this);">
          <span class="row" style="display:inline-block; margin-right:8px;">
            <input id="mp-name" class="input" style="width:160px;" type="text" placeholder="名称 (如 HP LaserJet)" />
          </span>
          <span class="row" style="display:inline-block; margin-right:8px;">
            <input id="mp-host" class="input" style="width:150px;" type="text" placeholder="IP 地址 (192.168.1.50)" />
          </span>
          <span class="row" style="display:inline-block; margin-right:8px;">
            <select id="mp-proto" class="input" style="width:120px;" onchange="onManualProtoChange()">
              <option value="ipp">IPP (631)</option>
              <option value="raw">RAW (9100)</option>
            </select>
          </span>
          <span class="row" style="display:inline-block; margin-right:8px;">
            <input id="mp-port" class="input" style="width:80px;" type="text" value="631" />
          </span>
          <span class="row" style="display:inline-block; margin-right:8px;">
            <input id="mp-rp" class="input" style="width:120px;" type="text" value="/ipp/print" />
          </span>
          <button type="submit" class="btn btn-primary btn-sm">添加</button>
        </form>
      </div>

      <div class="card">
        <div class="card-title">已授权访问设备</div>
        <div id="trusted-clients-box" class="muted">暂无数据</div>
      </div>
    </div>

    <!-- REMOTE TAB -->
    <div id="panel-remote" class="panel">
      <div class="card">
        <div class="card-title">配对新的远端打印主机</div>
        <form onsubmit="return submitPairHost(this);">
          <div class="row">
            <span class="label">邀请链接 (printailcat://...) 或 Tailcat 地址 (tc...)</span>
            <input id="pair-invite" class="input input-wide mono" type="text" placeholder="粘贴 printailcat://pair?addr=tc...&amp;pin=123456" />
          </div>
          <div class="row">
            <span style="display:inline-block; margin-right:10px;">
              <span class="label">6 位 PIN 码（如邀请链接已包含可留空）</span>
              <input id="pair-pin" class="input mono" style="width:160px;" type="text" placeholder="123456" />
            </span>
            <span style="display:inline-block; margin-right:10px;">
              <span class="label">主机备注名称（可选）</span>
              <input id="pair-name" class="input" style="width:200px;" type="text" placeholder="如：办公室电脑" />
            </span>
            <button type="submit" class="btn btn-primary" style="margin-top:18px;">连接并配对</button>
          </div>
        </form>
      </div>

      <div class="card">
        <div style="overflow:hidden; margin-bottom:8px;">
          <div class="card-title" style="float:left; margin:0;">已配对远端主机与打印机</div>
          <button type="button" class="btn btn-sm" style="float:right;" onclick="refreshPrinters()">刷新状态</button>
        </div>
        <div id="remote-hosts-box" class="muted">暂无已配对的远端主机</div>
      </div>

      <div id="install-local-box" class="card" style="display:none; border-color:#6366f1;">
        <div style="overflow:hidden; margin-bottom:10px;">
          <div class="card-title" style="float:left; margin:0;">添加到本机系统打印机与安装驱动</div>
          <button type="button" class="btn btn-sm" style="float:right;" onclick="closeInstallLocal()">关闭</button>
        </div>
        <div id="inst-target-label" class="muted" style="margin-bottom:10px;"></div>
        <form onsubmit="return submitInstallLocal();">
          <div class="row">
            <span class="label">本机显示名称</span>
            <input id="inst-name" class="input input-wide" type="text" />
          </div>
          <div class="row">
            <span class="label">连接与驱动模式</span>
            <select id="inst-mode" class="input" style="width:100%;" onchange="onLegacyModeChange()">
              <option value="pdf">免驱通用模式 (Win10/11 推荐，无需原厂驱动，避免乱码)</option>
              <option value="raw">原厂驱动模式 (RAW 端口 — 兼容 Win7–11，须安装主机同型号驱动)</option>
              <option value="ipp">系统 IPP 模式 (macOS / Linux / Win10+)</option>
            </select>
          </div>
          <div id="inst-driver-hint" class="info-box" style="display:none; margin-bottom:10px;"></div>
          <div id="inst-raw-fields">
            <div class="row">
              <span class="label">本机已安装驱动列表 <button type="button" class="btn btn-sm" onclick="loadLegacyDrivers(false)">刷新驱动</button> <button type="button" class="btn btn-sm" onclick="openDriverWizard()">Windows 驱动安装向导</button></span>
              <select id="inst-driver-sel" class="input" style="width:100%;" onchange="onLegacyDriverSelect()">
                <option value="">-- 正在加载本机驱动 --</option>
              </select>
            </div>
            <div class="row">
              <span class="label">驱动名称（须与已安装原厂驱动或 INF 中的型号名称一致）</span>
              <input id="inst-driver" class="input input-wide" type="text" placeholder="如：EPSON L6260 Series" />
            </div>
            <div id="inst-inf-row" class="row">
              <span class="label">可选：原厂驱动 INF 文件完整路径（若本机尚未安装该驱动可填写）</span>
              <input id="inst-inf" class="input input-wide mono" type="text" placeholder="如：D:\Drivers\EPSON\E_WF21NE.INF" />
            </div>
          </div>
          <div class="row">
            <label style="cursor:pointer;"><input id="inst-default" type="checkbox" /> 添加后设为系统默认打印机</label>
          </div>
          <div class="muted" style="margin-bottom:10px;">提示：添加打印机与端口时会弹出一次管理员权限确认 (UAC)，请点击「是」。</div>
          <button type="submit" id="inst-submit-btn" class="btn btn-primary">确认添加到本机</button>
        </form>
      </div>
    </div>

    <!-- JOBS TAB -->
    <div id="panel-jobs" class="panel">
      <div class="card">
        <div class="card-title">打印任务记录</div>
        <div id="jobs-box" class="muted">暂无打印任务记录</div>
      </div>
    </div>

    <!-- SETTINGS TAB -->
    <div id="panel-settings" class="panel">
      <div class="card">
        <div class="card-title">系统设置</div>
        <form onsubmit="return submitSettings(this);">
          <div class="row">
            <span class="label">本机设备名称</span>
            <input id="set-name" class="input" type="text" />
          </div>
          <div class="row">
            <label style="cursor:pointer;">
              <input id="set-lan" type="checkbox" />
              向本机所在局域网广播远端打印机（支持同 Wi-Fi 手机 AirPrint / Mopria）
            </label>
          </div>
          <button type="submit" class="btn btn-primary">保存设置</button>
        </form>
        <div id="version-box" class="muted" style="margin-top:16px;"></div>
      </div>

      <div class="card">
        <div style="overflow:hidden; margin-bottom:8px;">
          <div class="card-title" style="float:left; margin:0;">运行诊断日志</div>
          <button type="button" class="btn btn-sm" style="float:right;" onclick="loadLogs()">刷新日志</button>
        </div>
        <div id="log-path-box" class="muted" style="margin-bottom:6px;"></div>
        <textarea id="logs-box" class="input input-wide mono" rows="12" readonly="readonly" style="font-size:12px; background:#f8fafc;"></textarea>
      </div>
    </div>
  </div>

  <div id="toast" class="toast"></div>

  <script type="text/javascript">
    var currentState = null;
    var activeTab = 'host';
    var settingsInitialized = false;

    function byId(id) {
      return document.getElementById(id);
    }

    function esc(s) {
      if (s === null || s === undefined) return '';
      return String(s)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
    }

    function showToast(msg, isErr) {
      var el = byId('toast');
      el.innerHTML = esc(msg);
      el.className = isErr ? 'toast toast-err' : 'toast';
      el.style.display = 'block';
      setTimeout(function () {
        el.style.display = 'none';
      }, 3200);
    }

    function xhrJSON(method, url, body, cb) {
      var req = window.XMLHttpRequest ? new XMLHttpRequest() : new ActiveXObject('Microsoft.XMLHTTP');
      var target = url;
      if (method === 'GET') {
        target += (url.indexOf('?') >= 0 ? '&' : '?') + '_t=' + (new Date().getTime());
      }
      req.open(method, target, true);
      if (method === 'POST') {
        req.setRequestHeader('Content-Type', 'application/json');
      }
      req.onreadystatechange = function () {
        if (req.readyState !== 4) return;
        var data = null;
        try {
          data = req.responseText ? JSON.parse(req.responseText) : {};
        } catch (e) {
          data = {};
        }
        if (req.status >= 200 && req.status < 300) {
          cb(null, data);
        } else {
          cb(new Error((data && data.error) ? data.error : ('请求失败 (' + req.status + ')')), null);
        }
      };
      req.send(body ? JSON.stringify(body) : null);
    }

    function switchTab(name) {
      activeTab = name;
      var tabs = ['host', 'remote', 'jobs', 'settings'];
      for (var i = 0; i < tabs.length; i++) {
        var t = tabs[i];
        byId('panel-' + t).className = (t === name) ? 'panel panel-active' : 'panel';
        byId('tab-btn-' + t).className = (t === name) ? 'tab-btn tab-btn-active' : 'tab-btn';
      }
      if (name === 'settings') {
        loadLogs();
      }
    }

    function copyTextFromInput(inputId, label) {
      var el = byId(inputId);
      if (!el) return;
      el.focus();
      el.select();
      var ok = false;
      try {
        ok = document.execCommand('copy');
      } catch (e) {
        ok = false;
      }
      if (ok) {
        showToast('已复制' + label, false);
      } else {
        showToast('已全选，请按 Ctrl+C 复制' + label, false);
      }
    }

    function kindLabel(kind) {
      if (kind === 'usb_local') return '本机 / USB';
      if (kind === 'windows_shared') return 'Windows 共享';
      if (kind === 'cups') return 'CUPS 本机';
      if (kind === 'lan_ipp') return '局域网 IPP';
      if (kind === 'lan_raw') return '局域网 RAW';
      return kind || '';
    }

    function renderState(s) {
      currentState = s;
      var top = byId('top-status');
      var hs = s.hostStatus || {};
      if (hs.running) {
        top.innerHTML = esc(s.deviceName) + ' · 共享在线';
        top.className = 'status-pill status-online';
      } else {
        top.innerHTML = esc(s.deviceName) + (s.hostEnabled ? ' · 正在连接隧道' : ' · 已暂停');
        top.className = 'status-pill';
      }

      renderHostStatus(s);
      renderPairing(s);
      renderLocalPrinters(s);
      renderTrustedClients(s);
      renderRemoteHosts(s);
      renderJobs(s);

      if (!settingsInitialized) {
        byId('set-name').value = s.deviceName || '';
        byId('set-lan').checked = !!s.lanBroadcast;
        settingsInitialized = true;
      }
      byId('version-box').innerHTML = 'Printailcat v' + esc(s.version) + ' · 系统: ' + esc(s.os) + '/' + esc(s.arch);
    }

    function renderHostStatus(s) {
      var hs = s.hostStatus || {};
      var html = '';
      html += '<div class="row">';
      html += '<label style="cursor:pointer; font-weight:bold;">';
      html += '<input type="checkbox" ' + (s.hostEnabled ? 'checked="checked" ' : '') + 'onchange="toggleHost(this.checked)" /> ';
      html += '启用本机共享服务</label>';
      html += ' &nbsp;&nbsp;';
      html += hs.running
        ? '<span class="badge badge-ok">P2P 在线等待连接</span>'
        : (s.hostEnabled ? '<span class="badge badge-warn">正在连接 DERP / 启动隧道…</span> <button type="button" class="btn btn-sm" onclick="retryHost()">重试连接</button>' : '<span class="badge">已暂停</span>');
      html += '</div>';

      html += '<div class="row">';
      html += '<span class="label">本机固定 Tailcat 地址</span>';
      html += '<input id="host-tc-addr" class="input mono" style="width:75%;" type="text" readonly="readonly" value="' + esc(hs.tailcatAddr || '尚未就绪') + '" /> ';
      if (hs.tailcatAddr) {
        html += '<button type="button" class="btn btn-sm" onclick="copyTextFromInput(\'host-tc-addr\', \'地址\')">复制地址</button>';
      }
      html += '</div>';

      if (hs.lastError) {
        var extraHint = '';
        if (hs.lastError.indexOf('expired') >= 0 || hs.lastError.indexOf('not yet valid') >= 0) {
          extraHint = '<div style="margin-top:4px; color:#7f1d1d;">提示：请检查当前电脑的系统日期与时间是否准确（系统时间偏差过大会导致 TLS 证书校验失败）。</div>';
        }
        html += '<div class="err-box">隧道提示：' + esc(hs.lastError) + extraHint + '</div>';
      }
      byId('host-status-box').innerHTML = html;
    }

    function renderPairing(s) {
      var p = s.pairing;
      var hs = s.hostStatus || {};
      if (!p) {
        var html = '<div class="muted" style="margin-bottom:10px;">默认拒绝未授权设备连接。点击按钮开启 5 分钟临时配对窗口。</div>';
        html += '<button type="button" class="btn btn-primary" ' + (hs.running ? '' : 'disabled="disabled" ') + 'onclick="startPairing()">生成配对码</button>';
        byId('pairing-box').innerHTML = html;
        return;
      }

      var secsLeft = Math.max(0, Math.floor((new Date(p.expiresAt).getTime() - new Date().getTime()) / 1000));
      var mins = Math.floor(secsLeft / 60);
      var secs = secsLeft % 60;
      var padMins = (mins < 10 ? '0' : '') + mins;
      var padSecs = (secs < 10 ? '0' : '') + secs;

      var html2 = '<table><tr><td style="width:160px; border:0;">';
      html2 += '<img class="qr-img" src="/api/pairing/qr.png?t=' + (new Date().getTime()) + '" alt="配对二维码" />';
      html2 += '</td><td style="border:0;">';
      html2 += '<div class="muted">一次性 6 位配对 PIN（剩余 ' + padMins + ':' + padSecs + '）</div>';
      html2 += '<div class="pin-box">' + esc(p.pin) + '</div>';
      html2 += '<div class="row"><input id="pair-uri-box" class="input mono" style="width:72%;" type="text" readonly="readonly" value="' + esc(p.uri) + '" /> ';
      html2 += '<button type="button" class="btn btn-sm" onclick="copyTextFromInput(\'pair-uri-box\', \'邀请链接\')">复制邀请链接</button> ';
      html2 += '<button type="button" class="btn btn-danger btn-sm" onclick="cancelPairing()">关闭窗口</button></div>';
      html2 += '</td></tr></table>';
      byId('pairing-box').innerHTML = html2;
    }

    function renderLocalPrinters(s) {
      var list = s.localPrinters || [];
      if (list.length === 0) {
        byId('local-printers-box').innerHTML = '<div class="muted">未检测到本地或局域网打印机。</div>';
        return;
      }
      var html = '<table><tr><th>名称</th><th>类型</th><th>状态 / 驱动</th><th>共享</th></tr>';
      for (var i = 0; i < list.length; i++) {
        var p = list[i];
        html += '<tr>';
        html += '<td><strong>' + esc(p.name) + '</strong>' + (p.isDefault ? ' <span class="badge badge-ok">系统默认</span>' : '') + '</td>';
        html += '<td><span class="badge">' + esc(kindLabel(p.kind)) + '</span></td>';
        html += '<td class="muted">' + esc(p.status) + (p.driver ? (' · ' + esc(p.driver)) : '') + (p.targetHost ? (' · ' + esc(p.targetHost) + ':' + esc(p.targetPort)) : '') + '</td>';
        html += '<td>';
        html += '<label style="cursor:pointer;"><input type="checkbox" ' + (p.enabled ? 'checked="checked" ' : '') + 'onchange="togglePrinter(\'' + esc(p.id) + '\', this.checked)" /> ' + (p.enabled ? '已共享' : '已屏蔽') + '</label>';
        if (p.manual) {
          html += ' &nbsp;<button type="button" class="btn btn-danger btn-sm" onclick="removeManualPrinter(\'' + esc(p.id) + '\')">删除</button>';
        }
        html += '</td></tr>';
      }
      html += '</table>';
      byId('local-printers-box').innerHTML = html;
    }

    function renderTrustedClients(s) {
      var list = s.trustedClients || [];
      if (list.length === 0) {
        byId('trusted-clients-box').innerHTML = '<div class="muted">暂无已授权设备。</div>';
        return;
      }
      var html = '<table><tr><th>设备名称</th><th>公钥摘要</th><th>操作</th></tr>';
      for (var i = 0; i < list.length; i++) {
        var c = list[i];
        html += '<tr>';
        html += '<td><strong>' + esc(c.name) + '</strong></td>';
        html += '<td class="mono muted">' + esc(String(c.publicKey || '').slice(0, 28)) + '…</td>';
        html += '<td><button type="button" class="btn btn-danger btn-sm" onclick="revokeClient(\'' + esc(c.publicKey) + '\')">吊销权限</button></td>';
        html += '</tr>';
      }
      html += '</table>';
      byId('trusted-clients-box').innerHTML = html;
    }

    function renderRemoteHosts(s) {
      var hosts = s.remoteHosts || [];
      if (hosts.length === 0) {
        byId('remote-hosts-box').innerHTML = '<div class="muted">暂无已配对的远端主机。</div>';
        return;
      }
      var html = '';
      for (var i = 0; i < hosts.length; i++) {
        var h = hosts[i];
        var badge = h.status === 'connected'
          ? '<span class="badge badge-ok">在线' + (h.latencyMs > 0 ? ' (' + h.latencyMs + 'ms)' : '') + '</span>'
          : (h.status === 'connecting' ? '<span class="badge badge-warn">连接中</span>' : '<span class="badge badge-err">离线</span>');
        html += '<div style="border:1px solid #e2e8f0; border-radius:4px; padding:12px; margin-bottom:10px;">';
        html += '<div style="overflow:hidden;"><strong>' + esc(h.name) + '</strong> &nbsp;' + badge;
        html += '<button type="button" class="btn btn-danger btn-sm" style="float:right;" onclick="removeRemoteHost(\'' + esc(h.id) + '\')">移除主机</button></div>';
        if (h.lastError && h.status !== 'connected') {
          html += '<div class="muted" style="margin-top:4px;">' + esc(h.lastError) + '</div>';
        }
        var ps = h.printers || [];
        if (ps.length === 0) {
          html += '<div class="muted" style="margin-top:6px;">暂无共享打印机</div>';
        } else {
          html += '<table><tr><th>打印机</th><th>类型</th><th>本地代理地址</th><th>本机系统打印机</th></tr>';
          for (var j = 0; j < ps.length; j++) {
            var p = ps[j];
            html += '<tr>';
            html += '<td><strong>' + esc(p.name) + '</strong>' + (p.driver ? '<div class="muted">' + esc(p.driver) + '</div>' : '') + '</td>';
            html += '<td>' + esc(kindLabel(p.kind)) + '</td>';
            html += '<td class="mono" style="font-size:12px;">' + esc(p.localUrl) + (p.localRawAddr ? ('<div class="muted">RAW: ' + esc(p.localRawAddr) + '</div>') : '') + '</td>';
            html += '<td>';
            if (p.installedLocalName) {
              html += '<div style="margin-bottom:4px;"><span class="badge badge-ok">已添加：' + esc(p.installedLocalName) + '</span></div>';
              html += '<button type="button" class="btn btn-sm" onclick="openInstallLocal(' + i + ',' + j + ')">重新配置</button> ';
              html += '<button type="button" class="btn btn-sm" onclick="testLocalPrinter(' + i + ',' + j + ')">测试页</button> ';
              html += '<button type="button" class="btn btn-sm" onclick="propsLocalPrinter(' + i + ',' + j + ')">属性/换驱动</button> ';
              html += '<button type="button" class="btn btn-danger btn-sm" onclick="uninstallLocalPrinter(' + i + ',' + j + ')">移除本机</button>';
            } else {
              html += '<button type="button" class="btn btn-primary btn-sm" onclick="openInstallLocal(' + i + ',' + j + ')">添加到本机 / 安装驱动</button>';
            }
            html += '</td>';
            html += '</tr>';
          }
          html += '</table>';
        }
        html += '</div>';
      }
      byId('remote-hosts-box').innerHTML = html;
    }

    function renderJobs(s) {
      var jobs = s.jobs || [];
      if (jobs.length === 0) {
        byId('jobs-box').innerHTML = '<div class="muted">暂无打印任务记录。</div>';
        return;
      }
      var html = '<table><tr><th>方向</th><th>任务名</th><th>打印机</th><th>来源</th><th>状态</th></tr>';
      for (var i = 0; i < jobs.length; i++) {
        var j = jobs[i];
        html += '<tr>';
        html += '<td>' + (j.direction === 'incoming' ? '接收' : '发送') + '</td>';
        html += '<td>' + esc(j.jobName) + (j.error ? '<div class="err-box">' + esc(j.error) + '</div>' : '') + '</td>';
        html += '<td>' + esc(j.printerName) + '</td>';
        html += '<td>' + esc(j.source) + '</td>';
        html += '<td><span class="badge">' + esc(j.status) + '</span></td>';
        html += '</tr>';
      }
      html += '</table>';
      byId('jobs-box').innerHTML = html;
    }

    function loadState() {
      xhrJSON('GET', '/api/state', null, function (err, data) {
        if (err) {
          showToast(err.message, true);
          return;
        }
        renderState(data);
      });
    }

    function toggleHost(enabled) {
      xhrJSON('POST', '/api/host/toggle', { enabled: !!enabled }, function (err) {
        if (err) { showToast(err.message, true); }
        loadState();
      });
    }

    function retryHost() {
      showToast('正在重试连接 DERP 隧道…', false);
      xhrJSON('POST', '/api/host/retry', {}, function (err) {
        if (err) { showToast(err.message, true); }
        loadState();
      });
    }

    function startPairing() {
      xhrJSON('POST', '/api/pairing/start', {}, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已开启 5 分钟配对窗口', false);
        loadState();
      });
    }

    function cancelPairing() {
      xhrJSON('POST', '/api/pairing/cancel', {}, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已关闭配对窗口', false);
        loadState();
      });
    }

    function revokeClient(pk) {
      xhrJSON('POST', '/api/clients/revoke', { publicKey: pk }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已吊销设备权限', false);
        loadState();
      });
    }

    function togglePrinter(id, enabled) {
      xhrJSON('POST', '/api/printers/toggle', { printerId: id, enabled: !!enabled }, function (err) {
        if (err) { showToast(err.message, true); }
        loadState();
      });
    }

    function refreshPrinters() {
      xhrJSON('POST', '/api/printers/refresh', {}, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已触发重新扫描', false);
        loadState();
      });
    }

    function onManualProtoChange() {
      var proto = byId('mp-proto').value;
      byId('mp-port').value = (proto === 'raw') ? '9100' : '631';
    }

    function submitManualPrinter() {
      var name = byId('mp-name').value;
      var host = byId('mp-host').value;
      var proto = byId('mp-proto').value;
      var port = parseInt(byId('mp-port').value, 10) || 631;
      var rp = byId('mp-rp').value;
      xhrJSON('POST', '/api/printers/manual/add', {
        name: name, host: host, port: port, protocol: proto, resourcePath: rp
      }, function (err) {
        if (err) { showToast(err.message, true); return; }
        byId('mp-name').value = '';
        byId('mp-host').value = '';
        showToast('已添加网络打印机', false);
        loadState();
      });
      return false;
    }

    function removeManualPrinter(id) {
      xhrJSON('POST', '/api/printers/manual/remove', { id: id }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已删除打印机', false);
        loadState();
      });
    }

    function submitPairHost() {
      var invite = byId('pair-invite').value;
      var pin = byId('pair-pin').value;
      var name = byId('pair-name').value;
      xhrJSON('POST', '/api/remote/pair', { invite: invite, pin: pin, name: name }, function (err) {
        if (err) { showToast(err.message, true); return; }
        byId('pair-invite').value = '';
        byId('pair-pin').value = '';
        byId('pair-name').value = '';
        showToast('P2P 配对成功', false);
        loadState();
      });
      return false;
    }

    function removeRemoteHost(hostId) {
      xhrJSON('POST', '/api/remote/remove', { hostId: hostId }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已移除远端主机', false);
        loadState();
      });
    }

    function submitSettings() {
      var name = byId('set-name').value;
      var lan = byId('set-lan').checked;
      xhrJSON('POST', '/api/settings', { deviceName: name, lanBroadcast: !!lan }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('设置已保存', false);
        loadState();
      });
      return false;
    }

    var installTargetPrinter = null;
    var cachedDriverList = null;

    function getRemotePrinterByIndex(hi, pi) {
      if (!currentState || !currentState.remoteHosts) return null;
      var h = currentState.remoteHosts[hi];
      if (!h || !h.printers) return null;
      return h.printers[pi] || null;
    }

    function openInstallLocal(hi, pi) {
      var p = getRemotePrinterByIndex(hi, pi);
      if (!p) return;
      installTargetPrinter = p;
      byId('inst-target-label').innerHTML = '远端打印机：[' + esc(p.hostName) + '] ' + esc(p.name) + (p.driver ? (' · 远端驱动：' + esc(p.driver)) : '');
      var rawName = String(p.name || 'Printailcat');
      var parts = rawName.split('\\');
      var base = parts[parts.length - 1] || rawName;
      byId('inst-name').value = base.replace(/[,\/!]/g, ' ') + ' (' + (p.hostName || 'Printailcat') + ')';
      byId('inst-mode').value = p.localRawPort ? 'pdf' : 'ipp';
      byId('inst-driver').value = '';
      byId('inst-inf').value = '';
      byId('inst-default').checked = false;
      byId('inst-driver-hint').style.display = 'none';
      byId('install-local-box').style.display = 'block';
      syncLegacyInstallModeUI();
      loadLegacyDrivers(true);
    }

    function closeInstallLocal() {
      byId('install-local-box').style.display = 'none';
      installTargetPrinter = null;
    }

    function syncLegacyInstallModeUI() {
      var mode = byId('inst-mode').value;
      byId('inst-raw-fields').style.display = (mode === 'pdf') ? 'none' : 'block';
      byId('inst-inf-row').style.display = (mode === 'raw') ? 'block' : 'none';
      updateLegacyDriverHint();
    }

    function updateLegacyDriverHint() {
      var hintEl = byId('inst-driver-hint');
      if (!cachedDriverList) {
        hintEl.style.display = 'none';
        return;
      }
      var mode = byId('inst-mode').value;
      var remoteDrv = (installTargetPrinter && installTargetPrinter.driver) ? installTargetPrinter.driver : '未知型号';
      if (cachedDriverList.matchedVendorDriver) {
        hintEl.className = 'info-box';
        hintEl.style.display = 'block';
        hintEl.innerHTML = '已在本机匹配到与主机一致的原厂驱动：<strong>' + esc(cachedDriverList.matchedVendorDriver) + '</strong>';
      } else if (mode === 'pdf') {
        hintEl.className = 'info-box';
        hintEl.style.display = 'block';
        hintEl.innerHTML = '未在本机检测到原厂驱动（' + esc(remoteDrv) + '），将使用系统内置 <strong>Microsoft Print To PDF</strong> 零驱动矢量通道静默打印，避免乱码。';
      } else if (mode === 'raw') {
        hintEl.className = 'err-box';
        hintEl.style.display = 'block';
        hintEl.innerHTML = '提示：未在本机检测到「' + esc(remoteDrv) + '」原厂驱动。切勿选择 Microsoft IPP / XPS 等通用驱动用于 RAW 模式（会造成乱码）；请填写对应原厂驱动/INF 路径，或直接使用左侧「快速打印文件」。';
      } else {
        hintEl.style.display = 'none';
      }
    }

    function loadLegacyDrivers(isInitial) {
      var hint = (installTargetPrinter && installTargetPrinter.driver) ? installTargetPrinter.driver : '';
      xhrJSON('GET', '/api/local/drivers?hint=' + encodeURIComponent(hint), null, function (err, data) {
        if (err) { showToast(err.message, true); return; }
        cachedDriverList = data;
        var sel = byId('inst-driver-sel');
        var list = (data && data.drivers) ? data.drivers : [];
        var html = '<option value="">-- 从本机已安装驱动选择 (' + list.length + ') --</option>';
        for (var i = 0; i < list.length; i++) {
          html += '<option value="' + esc(list[i]) + '">' + esc(list[i]) + '</option>';
        }
        sel.innerHTML = html;

        if (isInitial && data) {
          if (data.os === 'windows') {
            if (data.matchedVendorDriver && installTargetPrinter && installTargetPrinter.localRawPort) {
              byId('inst-mode').value = 'raw';
              byId('inst-driver').value = data.matchedVendorDriver;
              sel.value = data.matchedVendorDriver;
            } else if (data.hasMicrosoftPdf && installTargetPrinter && installTargetPrinter.localRawPort) {
              byId('inst-mode').value = 'pdf';
              byId('inst-driver').value = data.microsoftPdfDriver || 'Microsoft Print To PDF';
            } else if (installTargetPrinter && installTargetPrinter.localRawPort) {
              byId('inst-mode').value = 'raw';
              byId('inst-driver').value = '';
            } else {
              byId('inst-mode').value = 'ipp';
              byId('inst-driver').value = 'Microsoft IPP Class Driver';
            }
          } else {
            byId('inst-mode').value = 'ipp';
            byId('inst-driver').value = 'everywhere';
          }
        }
        syncLegacyInstallModeUI();
      });
    }

    function onLegacyDriverSelect() {
      var val = byId('inst-driver-sel').value;
      if (val) {
        byId('inst-driver').value = val;
      }
    }

    function onLegacyModeChange() {
      var mode = byId('inst-mode').value;
      if (mode === 'pdf') {
        byId('inst-driver').value = (cachedDriverList && cachedDriverList.microsoftPdfDriver) ? cachedDriverList.microsoftPdfDriver : 'Microsoft Print To PDF';
      } else if (mode === 'ipp') {
        byId('inst-driver').value = (cachedDriverList && cachedDriverList.os && cachedDriverList.os !== 'windows') ? 'everywhere' : 'Microsoft IPP Class Driver';
      } else {
        byId('inst-driver').value = (cachedDriverList && cachedDriverList.matchedVendorDriver) ? cachedDriverList.matchedVendorDriver : '';
      }
      syncLegacyInstallModeUI();
    }

    function openDriverWizard() {
      xhrJSON('POST', '/api/local/drivers/wizard', {}, function (err) {
        if (err) { showToast(err.message, true); }
      });
    }

    function submitInstallLocal() {
      if (!installTargetPrinter) return false;
      var btn = byId('inst-submit-btn');
      btn.disabled = true;
      btn.innerHTML = '正在添加…';
      var instMode = byId('inst-mode').value;
      var payload = {
        hostId: installTargetPrinter.hostId,
        printerId: installTargetPrinter.id,
        printerName: byId('inst-name').value,
        mode: instMode,
        driverName: byId('inst-driver').value,
        infPath: (instMode === 'raw') ? byId('inst-inf').value : '',
        localPort: installTargetPrinter.localPort,
        localRawPort: installTargetPrinter.localRawPort || 0,
        resourcePath: installTargetPrinter.resourcePath || '',
        setDefault: !!byId('inst-default').checked
      };
      xhrJSON('POST', '/api/local/printers/install', payload, function (err, res) {
        btn.disabled = false;
        btn.innerHTML = '确认添加到本机';
        if (err) {
          showToast(err.message, true);
          return;
        }
        showToast((res && res.message) ? res.message : '已添加到本机打印机', false);
        closeInstallLocal();
        loadState();
      });
      return false;
    }

    function testLocalPrinter(hi, pi) {
      var p = getRemotePrinterByIndex(hi, pi);
      if (!p || !p.installedLocalName) return;
      xhrJSON('POST', '/api/local/printers/testpage', { printerName: p.installedLocalName }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已发送测试页到：' + p.installedLocalName, false);
      });
    }

    function propsLocalPrinter(hi, pi) {
      var p = getRemotePrinterByIndex(hi, pi);
      if (!p || !p.installedLocalName) return;
      xhrJSON('POST', '/api/local/printers/properties', { printerName: p.installedLocalName }, function (err) {
        if (err) { showToast(err.message, true); }
      });
    }

    function uninstallLocalPrinter(hi, pi) {
      var p = getRemotePrinterByIndex(hi, pi);
      if (!p || !p.installedLocalName) return;
      xhrJSON('POST', '/api/local/printers/uninstall', {
        printerName: p.installedLocalName,
        portName: p.installedPortName || ''
      }, function (err) {
        if (err) { showToast(err.message, true); return; }
        showToast('已从本机移除：' + p.installedLocalName, false);
        loadState();
      });
    }

    function loadLogs() {
      xhrJSON('GET', '/api/logs', null, function (err, data) {
        if (err) return;
        byId('log-path-box').innerHTML = (data && data.path) ? ('日志文件：' + esc(data.path)) : '';
        var lines = (data && data.lines) ? data.lines : [];
        byId('logs-box').value = lines.join('\n');
      });
    }

    loadState();
    setInterval(loadState, 3000);
  </script>
</body>
</html>
`
