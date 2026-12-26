package httpserver

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func healthPayload() map[string]any {
	return map[string]any{
		"ok":      true,
		"service": serviceName,
		"version": serviceVersion,
		"time":    time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthPayload())
}

type scenario struct {
	ID              string `json:"id"`
	Category        string `json:"category"`
	Name            string `json:"name"`
	Method          string `json:"method"`
	Path            string `json:"path"`
	Protocol        string `json:"protocol"`
	ExpectedCapture string `json:"expected_capture"`
	Note            string `json:"note"`
}

func (a *App) handleScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scenarios": scenarioCatalog()})
}

func scenarioCatalog() []scenario {
	return []scenario{
		{"health", "基础HTTP", "健康检查", "GET", "/api/v1/health", "http", "明文直接可见", "返回服务版本与 RFC3339 时间"},
		{"echo", "基础HTTP", "任意方法回显", "POST", "/api/v1/echo", "http", "明文直接可见", "回显 header/query/body/SHA256/TLS 信息，用于比对改包"},
		{"json", "基础HTTP", "确定性嵌套 JSON", "GET", "/api/v1/json?depth=2&items=5", "http", "明文直接可见", "含中文、emoji、浮点、布尔、null"},
		{"json_echo", "基础HTTP", "JSON 规范化回显", "POST", "/api/v1/json/echo", "http", "明文直接可见", "返回压缩 canonical JSON 与顶层键数"},
		{"form", "基础HTTP", "HTML 表单提交", "POST", "/api/v1/form", "http", "明文直接可见", "application/x-www-form-urlencoded"},
		{"upload", "基础HTTP", "多文件上传", "POST", "/api/v1/upload", "http", "明文直接可见", "multipart/form-data 上限 32 MiB"},
		{"download", "基础HTTP", "文件下载与 SHA256", "GET", "/api/v1/download?type=bin&size=256", "http", "明文直接可见", "带 Content-Disposition 与 X-Content-SHA256"},
		{"status", "状态与认证", "自定义状态码", "GET", "/api/v1/status/418", "http", "明文直接可见", "测试非 200 状态处理"},
		{"redirect", "状态与认证", "302 重定向链", "GET", "/api/v1/redirect?n=3", "http", "明文直接可见", "相对跳转防开放重定向"},
		{"cookies", "状态与认证", "Cookie 种植与读取", "GET", "/api/v1/cookies/set?name=dd_test&value=1", "http", "明文直接可见", "SameSite=Lax; Path=/"},
		{"auth_basic", "状态与认证", "Basic 认证", "GET", "/api/v1/auth/basic", "http", "Base64 凭据可被解码改包", "admin / range123"},
		{"auth_bearer", "状态与认证", "Bearer Token", "GET", "/api/v1/auth/bearer", "http", "Header 明文可替换", "Bearer test-range-token"},
		{"auth_apikey", "状态与认证", "API Key 认证", "GET", "/api/v1/auth/apikey", "http", "Header/query 可改包", "X-API-Key: range-key-123"},
		{"etag", "状态与认证", "ETag 缓存 304", "GET", "/api/v1/etag", "http", "If-None-Match 可观测", "固定 ETag \"dd-range-v1\""},
		{"gzip", "编码与流式", "gzip 压缩响应", "GET", "/api/v1/gzip?size=64", "http", "代理需解压后检查", "Content-Encoding: gzip"},
		{"deflate", "编码与流式", "deflate 压缩响应", "GET", "/api/v1/deflate?size=64", "http", "zlib 流", "Content-Encoding: deflate"},
		{"chunked", "编码与流式", "Chunked 分块响应", "GET", "/api/v1/chunked?chunks=8&interval_ms=200", "http", "流式分块逐步到达", "每段 Flush 一行 JSON"},
		{"large", "编码与流式", "大响应体", "GET", "/api/v1/large?mb=5", "http", "测试抓包大 Body 落盘", "默认 2 MiB 最大 50 MiB"},
		{"slow", "编码与流式", "慢响应超时测试", "GET", "/api/v1/slow?ms=3000", "http", "测试代理超时设置", "延迟指定毫秒"},
		{"sse", "编码与流式", "SSE 服务端推送", "GET", "/api/v1/sse?count=10&interval_ms=500", "sse", "代理需支持流式不缓冲", "text/event-stream 每帧 Flush"},
		{"http2", "编码与流式", "HTTP/2 协议探测", "GET", "/api/v1/http2", "http2", "h2c 明文 / h2 over TLS", "返回 proto 与 ALPN"},
		{"ws_echo", "WebSocket", "WS 文本/二进制回显", "GET", "/ws/echo", "ws", "WS 升级与帧可捕获", "支持 {\"op\":\"info\"} 查询连接信息"},
		{"ws_chat", "WebSocket", "WS 聊天室广播", "GET", "/ws/chat?room=lobby&name=alice", "ws", "多连接帧广播可捕获", "join/msg/leave 三类消息"},
		{"ws_heartbeat", "WebSocket", "WS Ping/Pong 心跳", "GET", "/ws/heartbeat?interval_ms=1000", "ws", "Ping/Pong 控制帧观测", "返回 pong_rtt 与应用层心跳"},
		{"ws_sub", "WebSocket", "WS 子协议协商", "GET", "/ws/subprotocol", "ws", "Sec-WebSocket-Protocol 观测", "支持 dd.proto.v1 / dd.proto.v2"},
		{"grpc_echo", "gRPC", "gRPC 一元 Echo", "POST", "/dd.range.v1.Range/Echo", "grpc", "HTTPS h2 需 MITM 解密", "message/metadata/peer 回显"},
		{"grpc_server_stream", "gRPC", "gRPC 服务端流", "POST", "/dd.range.v1.Range/ServerStream", "grpc", "HTTP/2 DATA 帧流", "按 interval 推送 StreamChunk"},
		{"grpc_client_stream", "gRPC", "gRPC 客户端流", "POST", "/dd.range.v1.Range/ClientStream", "grpc", "HTTP/2 客户端流", "汇总条数与字节数"},
		{"grpc_bidi", "gRPC", "gRPC 双向流", "POST", "/dd.range.v1.Range/BidiStream", "grpc", "HTTP/2 全双工流", "原样回显 seq/payload"},
		{"mtls", "mTLS", "双向 TLS 认证信息", "GET", "/api/v1/anti/mtls-info", "https", "双向证书客户端证书需透传", "18444 强制客户端证书"},
		{"anti_proxy", "反抓包", "代理特征头检测", "GET", "/api/v1/anti/proxy-check?block=1", "http", "检测 Via/XFF/Forwarded 等", "命中代理特征返回 403"},
		{"anti_ua", "反抓包", "User-Agent 白名单", "GET", "/api/v1/anti/ua-check", "http", "测试改 UA 绕过", "UA 必须包含 DDRange/"},
		{"anti_sign", "反抓包", "自定义签名头校验", "GET", "/api/v1/anti/header-sign", "http", "测试改包后签名失效与重签", "hex(sha256(token+\"|dd-salt\"))"},
		{"cors_open", "CORS", "宽松跨域", "GET", "/api/v1/health", "http", "ACAO: *", "支持 OPTIONS 预检 204"},
		{"cors_restrict", "CORS", "受限跨域", "GET", "/api/v1/cors/restricted", "http", "ACAO: https://allowed.example", "测试跨源拦截"},
		{"h5", "H5", "H5 测试面板", "GET", "/", "http", "HTML/JS/CSS 静态资源", "内嵌页面与相对路径资源缓存"},
	}
}

func (a *App) handleEcho(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEchoBody))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "BODY_TOO_LARGE", "读取请求体失败或超出 32 MiB 上限: "+err.Error())
		return
	}
	headers := make(map[string][]string, len(r.Header)+1)
	for k, v := range r.Header {
		headers[k] = append([]string(nil), v...)
	}
	headers["Host"] = []string{r.Host}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"method":      r.Method,
		"path":        r.URL.Path,
		"raw_query":   r.URL.RawQuery,
		"headers":     headers,
		"query":       r.URL.Query(),
		"body_text":   string(body),
		"body_base64": base64.StdEncoding.EncodeToString(body),
		"body_size":   len(body),
		"body_sha256": sha256Hex(body),
		"remote_addr": r.RemoteAddr,
		"tls":         tlsInfo(r),
		"server_time": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func nestedValue(depth int, seed int) map[string]any {
	m := map[string]any{
		"zh":    fmt.Sprintf("叮咚样本-%d", seed),
		"emoji": "🚀🎯",
		"pi":    3.14159 + float64(seed)*0.01,
		"ok":    seed%2 == 0,
		"none":  nil,
		"long":  strings.Repeat("ab中文", 8),
		"depth": depth,
	}
	if depth > 0 {
		m["child"] = nestedValue(depth-1, seed+1)
	}
	return m
}

func (a *App) handleJSON(w http.ResponseWriter, r *http.Request) {
	depth := queryInt(r, "depth", 2, 1, 5)
	items := queryInt(r, "items", 5, 1, 100)
	list := make([]map[string]any, 0, items)
	for i := 1; i <= items; i++ {
		item := nestedValue(depth, i)
		item["id"] = i
		list = append(list, item)
	}
	resp := map[string]any{"ok": true, "depth": depth, "count": items, "items": list}
	if sizeKB := r.URL.Query().Get("size"); sizeKB != "" {
		target := queryInt(r, "size", 0, 0, 20480) * 1024
		if target > 0 {
			b, _ := json.Marshal(resp)
			// `,"pad":""` adds 9 bytes plus the string content length.
			padLen := target - len(b) - 9
			if padLen < 0 {
				padLen = 0
			}
			resp["pad"] = strings.Repeat("A", padLen)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleJSONEcho(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON", "读取失败或超出 16 MiB 上限")
		return
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	canonical, _ := json.Marshal(v)
	keys := 0
	switch t := v.(type) {
	case map[string]any:
		keys = len(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"keys":      keys,
		"canonical": string(canonical),
		"size":      len(canonical),
	})
}
