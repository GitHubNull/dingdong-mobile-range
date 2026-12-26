(function () {
  'use strict';
  document.getElementById('origin').textContent = location.origin;
  document.getElementById('protocol').textContent = location.protocol;
  document.getElementById('ua').textContent = navigator.userAgent;
  var baseInput = document.getElementById('baseUrl');
  baseInput.value = location.origin;
  var corsInput = document.getElementById('corsUrl');
  corsInput.value = location.protocol === 'https:' ? 'http://' + location.hostname + ':18081/api/v1/health' : 'https://' + location.hostname + ':18443/api/v1/health';

  document.querySelectorAll('[data-base]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      baseInput.value = btn.getAttribute('data-base') || location.origin;
    });
  });

  function base() { return baseInput.value.replace(/\/+$/, ''); }
  function wsBase() {
    var b = base();
    if (b.indexOf('https://') === 0) return 'wss://' + b.slice(8);
    if (b.indexOf('http://') === 0) return 'ws://' + b.slice(7);
    return b;
  }
  function headersObj(h) {
    var out = {};
    h.forEach(function (v, k) { out[k] = v; });
    return out;
  }
  function addResult(title, status, ms, reqInfo, respHeaders, bodyText) {
    var wrap = document.getElementById('results');
    var div = document.createElement('div');
    div.className = 'item ' + (status >= 200 && status < 400 ? 's-ok' : 's-err');
    var head = document.createElement('div');
    head.className = 'item-head';
    head.innerHTML = '<span>' + esc(title) + '</span><span>状态: ' + status + '</span><span>耗时: ' + ms.toFixed(1) + ' ms</span>';
    div.appendChild(head);
    if (reqInfo) div.appendChild(pre('请求摘要: ' + reqInfo));
    if (respHeaders) div.appendChild(pre('响应头: ' + JSON.stringify(respHeaders)));
    div.appendChild(pre('响应体预览: ' + (bodyText || '').slice(0, 4000)));
    wrap.insertBefore(div, wrap.firstChild);
  }
  function addInfo(title, text) { addResult(title, 200, 0, '', null, text); }
  function pre(t) { var p = document.createElement('pre'); p.textContent = t; return p; }
  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; }); }

  async function doFetch(label, pathOrUrl, opts) {
    opts = opts || {};
    var url = pathOrUrl.indexOf('http') === 0 ? pathOrUrl : base() + pathOrUrl;
    var t0 = performance.now();
    try {
      var resp = await fetch(url, opts);
      var ct = resp.headers.get('content-type') || '';
      var text;
      if (ct.indexOf('application/octet-stream') >= 0 || ct.indexOf('image/') >= 0) {
        var buf = await resp.arrayBuffer();
        text = '[binary ' + buf.byteLength + ' bytes] sha256 header=' + (resp.headers.get('x-content-sha256') || 'n/a');
      } else {
        text = await resp.text();
      }
      var ms = performance.now() - t0;
      var reqSum = opts.method || 'GET';
      if (opts.headers) reqSum += ' headers=' + JSON.stringify(opts.headers);
      if (opts.body) reqSum += ' body=' + (typeof opts.body === 'string' ? opts.body.slice(0, 200) : '[binary/form]');
      addResult(label + ' -> ' + url, resp.status, ms, reqSum, headersObj(resp.headers), text);
    } catch (e) {
      addResult(label + ' 失败（可能是 CORS 拦截或证书错误） -> ' + url, 0, performance.now() - t0, '', null, String(e));
    }
  }

  document.querySelectorAll('[data-req]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var parts = btn.getAttribute('data-req').split('|');
      doFetch(parts[0] + ' ' + parts[1], parts[1], { method: parts[0] });
    });
  });
  document.getElementById('pingBtn').onclick = function () { doFetch('健康检查', '/api/v1/health'); };
  document.getElementById('postJsonBtn').onclick = function () {
    doFetch('POST JSON', '/api/v1/json/echo', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: '叮咚', emoji: '😀', n: 42, ok: true }) });
  };
  document.getElementById('echoBtn').onclick = function () {
    doFetch('POST /echo', '/api/v1/echo?from=h5', { method: 'POST', headers: { 'X-Custom-Test': 'h5-value', 'Content-Type': 'text/plain' }, body: 'Hello 叮咚 echo! 0123456789' });
  };
  document.getElementById('formBtn').onclick = function () {
    doFetch('POST form', '/api/v1/form', { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: 'username=dd_tester&comment=抓包测试&enabled=yes' });
  };
  document.getElementById('uploadFile').onchange = function (ev) {
    var fd = new FormData();
    Array.from(ev.target.files || []).forEach(function (f, i) { fd.append('file' + i, f); });
    fd.append('remark', 'h5-upload');
    doFetch('上传文件', '/api/v1/upload', { method: 'POST', body: fd });
  };
  document.getElementById('statusBtn').onclick = function () {
    var code = prompt('状态码(100-599)', '418') || '418';
    doFetch('状态码 ' + code, '/api/v1/status/' + encodeURIComponent(code));
  };
  document.getElementById('basicBtn').onclick = function () {
    doFetch('Basic 认证', '/api/v1/auth/basic', { headers: { Authorization: 'Basic ' + btoa('admin:range123') } });
  };
  document.getElementById('bearerBtn').onclick = function () {
    doFetch('Bearer 认证', '/api/v1/auth/bearer', { headers: { Authorization: 'Bearer test-range-token' } });
  };
  document.getElementById('apikeyBtn').onclick = function () {
    doFetch('API Key', '/api/v1/auth/apikey', { headers: { 'X-API-Key': 'range-key-123' } });
  };
  document.getElementById('etagBtn').onclick = function () {
    doFetch('ETag 首次', '/api/v1/etag').then(function () {
      return doFetch('ETag 带 If-None-Match', '/api/v1/etag', { headers: { 'If-None-Match': '"dd-range-v1"' } });
    });
  };

  // 纯 JS SHA-256（兼容非安全上下文 http://局域网IP 无 crypto.subtle 的情况）
  function sha256Hex(ascii) {
    function rotr(n, x) { return (x >>> n) | (x << (32 - n)); }
    var K = [0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2];
    var H = [0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19];
    var bytes = unescape(encodeURIComponent(ascii));
    var bitLen = bytes.length * 8;
    bytes += String.fromCharCode(0x80);
    while (bytes.length % 64 !== 56) bytes += '\x00';
    for (var i = 0; i < 8; i++) bytes += String.fromCharCode((i < 4 ? 0 : (bitLen >>> ((7 - i) * 8)) & 0xff));
    for (var b = 0; b < bytes.length; b += 64) {
      var w = new Array(64);
      for (var t = 0; t < 16; t++) w[t] = (bytes.charCodeAt(b + t * 4) << 24) | (bytes.charCodeAt(b + t * 4 + 1) << 16) | (bytes.charCodeAt(b + t * 4 + 2) << 8) | bytes.charCodeAt(b + t * 4 + 3);
      for (var t2 = 16; t2 < 64; t2++) {
        var s0 = rotr(7, w[t2 - 15]) ^ rotr(18, w[t2 - 15]) ^ (w[t2 - 15] >>> 3);
        var s1 = rotr(17, w[t2 - 2]) ^ rotr(19, w[t2 - 2]) ^ (w[t2 - 2] >>> 10);
        w[t2] = (w[t2 - 16] + s0 + w[t2 - 7] + s1) | 0;
      }
      var a = H[0], c = H[2], d = H[3], e = H[4], f = H[5], g = H[6], h = H[7], bb = H[1];
      for (var i2 = 0; i2 < 64; i2++) {
        var S1 = rotr(6, e) ^ rotr(11, e) ^ rotr(25, e);
        var ch = (e & f) ^ (~e & g);
        var t1 = (h + S1 + ch + K[i2] + w[i2]) | 0;
        var S0 = rotr(2, a) ^ rotr(13, a) ^ rotr(22, a);
        var maj = (a & bb) ^ (a & c) ^ (bb & c);
        var t2v = (S0 + maj) | 0;
        h = g; g = f; f = e; e = (d + t1) | 0; d = c; c = bb; bb = a; a = (t1 + t2v) | 0;
      }
      H[0] = (H[0] + a) | 0; H[1] = (H[1] + bb) | 0; H[2] = (H[2] + c) | 0; H[3] = (H[3] + d) | 0;
      H[4] = (H[4] + e) | 0; H[5] = (H[5] + f) | 0; H[6] = (H[6] + g) | 0; H[7] = (H[7] + h) | 0;
    }
    return H.map(function (x) { return ('00000000' + (x >>> 0).toString(16)).slice(-8); }).join('');
  }

  document.getElementById('proxySpoofBtn').onclick = function () {
    doFetch('proxy-check 伪造代理头', '/api/v1/anti/proxy-check?block=1', { headers: { Via: '1.1 mitmproxy', 'X-Forwarded-For': '203.0.113.9' } });
  };
  document.getElementById('signBtn').onclick = function () {
    var token = 'dd-token-' + Math.floor(Math.random() * 100000);
    doFetch('签名头正确', '/api/v1/anti/header-sign', { headers: { 'X-Range-Token': token, 'X-Range-Sign': sha256Hex(token + '|dd-salt') } });
  };
  document.getElementById('signBadBtn').onclick = function () {
    doFetch('签名头错误', '/api/v1/anti/header-sign', { headers: { 'X-Range-Token': 'dd-token-bad', 'X-Range-Sign': 'deadbeef' } });
  };
  document.getElementById('corsFetchBtn').onclick = function () {
    doFetch('CORS 跨源 fetch', corsInput.value);
  };

  // SSE
  var es = null;
  document.getElementById('sseToggle').onclick = function () {
    if (es) { es.close(); es = null; document.getElementById('sseToggle').textContent = '开启 SSE'; addInfo('SSE 关闭', 'EventSource closed'); return; }
    var url = base() + '/api/v1/sse?count=0&interval_ms=1000';
    es = new EventSource(url);
    document.getElementById('sseToggle').textContent = '关闭 SSE';
    addInfo('SSE 开启', url);
    es.addEventListener('tick', function (ev) { addInfo('SSE tick', ev.data); });
    es.onerror = function () { addResult('SSE error', 0, 0, '', null, 'EventSource onerror'); };
  };

  // WebSocket echo
  var ws = null;
  document.getElementById('wsEchoBtn').onclick = function () {
    if (ws) { ws.close(); }
    ws = new WebSocket(wsBase() + '/ws/echo');
    ws.binaryType = 'arraybuffer';
    ws.onopen = function () { addInfo('WS Echo 已连接', ws.url); ws.send('{"op":"info"}'); };
    ws.onmessage = function (ev) {
      if (ev.data instanceof ArrayBuffer) {
        addInfo('WS 收到二进制帧', 'bytes=' + ev.data.byteLength + ' hex=' + Array.from(new Uint8Array(ev.data)).map(function (b) { return ('0' + b.toString(16)).slice(-2); }).join(''));
      } else {
        addInfo('WS 收到文本', ev.data);
      }
    };
    ws.onclose = function () { addInfo('WS Echo 已断开', ''); };
    ws.onerror = function () { addResult('WS error', 0, 0, '', null, 'WebSocket error'); };
  };
  document.getElementById('wsSendBtn').onclick = function () {
    if (!ws || ws.readyState !== 1) { addInfo('WS 未连接', '请先点击 WS Echo 连接'); return; }
    var text = document.getElementById('wsText').value;
    ws.send(text);
  };
  document.getElementById('wsBinBtn').onclick = function () {
    if (!ws || ws.readyState !== 1) { addInfo('WS 未连接', '请先点击 WS Echo 连接'); return; }
    ws.send(new Uint8Array([0x00, 0x01, 0x7f, 0x80, 0xff, 0x44, 0x44]));
  };
  document.getElementById('wsCloseBtn').onclick = function () { if (ws) ws.close(); };

  // WS chat
  var chatWs = null;
  document.getElementById('wsChatBtn').onclick = function () {
    if (chatWs) chatWs.close();
    chatWs = new WebSocket(wsBase() + '/ws/chat?room=lobby&name=h5_' + Math.floor(Math.random() * 1000));
    chatWs.onmessage = function (ev) { addInfo('Chat 消息', ev.data); };
  };
  document.getElementById('wsChatSendBtn').onclick = function () {
    if (chatWs && chatWs.readyState === 1) chatWs.send(document.getElementById('wsText').value);
  };
  document.getElementById('wsSubBtn').onclick = function () {
    var s = new WebSocket(wsBase() + '/ws/subprotocol', ['dd.proto.v2', 'dd.proto.v1']);
    var got = 0;
    s.onopen = function () { addInfo('WS 子协议握手成功', 'selected=' + s.protocol); s.send('ping-sub'); };
    s.onmessage = function (ev) { addInfo('WS 子协议消息 #' + (++got), ev.data); if (got >= 2) s.close(); };
  };

  document.getElementById('clearBtn').onclick = function () { document.getElementById('results').innerHTML = ''; };
})();
