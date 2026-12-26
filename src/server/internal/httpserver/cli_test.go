package httpserver

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dingdong-mobile-range/server/internal/cli"
)

func newCLIApp(cfg cli.Config) *App {
	return NewAppWithOptions(false, AppOptions{CLIConfig: &cfg})
}

func serveApp(t *testing.T, h http.Handler, method, path, remote, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeCLI(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return m
}

func errorCodeOf(t *testing.T, m map[string]any) string {
	t.Helper()
	errObj, _ := m["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

func TestCLILoopbackStatusAndCommands(t *testing.T) {
	app := newCLIApp(cli.Config{Enabled: true, Profile: "dev"})
	h := app.Handler()

	rec := serveApp(t, h, http.MethodGet, "/cli/v1/status", "127.0.0.1:40000", "", nil)
	if rec.Code != 200 {
		t.Fatalf("loopback status = %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CLI response must not carry CORS header, got %q", got)
	}
	m := decodeCLI(t, rec)
	res := m["result"].(map[string]any)
	if m["ok"] != true || res["name"] != "dingdong-mobile-range" || res["version"] != "0.1.0" ||
		res["profile"] != "dev" || res["cliEnabled"] != true {
		t.Fatalf("bad status: %v", m)
	}
	cmds, _ := res["commands"].([]any)
	if len(cmds) != 5 {
		t.Fatalf("commands = %v", cmds)
	}

	// invoke health / scenarios reuse business logic
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"health","args":{}}`, nil)
	if rec.Code != 200 {
		t.Fatalf("invoke health = %d %s", rec.Code, rec.Body.String())
	}
	hm := decodeCLI(t, rec)["result"].(map[string]any)
	if hm["service"] != "dingdong-mobile-range" || hm["version"] != "0.1.0" || hm["ok"] != true {
		t.Fatalf("health result wrong: %v", hm)
	}
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"scenarios"}`, nil)
	sm := decodeCLI(t, rec)["result"].(map[string]any)
	items, _ := sm["scenarios"].([]any)
	if rec.Code != 200 || len(items) < 25 {
		t.Fatalf("scenarios result wrong: code=%d len=%d", rec.Code, len(items))
	}
	// status command via invoke
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"status"}`, nil)
	if rec.Code != 200 || decodeCLI(t, rec)["result"].(map[string]any)["name"] != "dingdong-mobile-range" {
		t.Fatalf("invoke status failed: %d %s", rec.Code, rec.Body.String())
	}

	// unknown command / malformed request
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"missing"}`, nil)
	if rec.Code != 404 || errorCodeOf(t, decodeCLI(t, rec)) != "unknown_command" {
		t.Fatalf("unknown command: %d %s", rec.Code, rec.Body.String())
	}
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{bad`, nil)
	if rec.Code != 400 || errorCodeOf(t, decodeCLI(t, rec)) != "bad_request" {
		t.Fatalf("bad json: %d %s", rec.Code, rec.Body.String())
	}

	// Origin header forbidden even on loopback, without CORS
	rec = serveApp(t, h, http.MethodGet, "/cli/v1/status", "127.0.0.1:40000", "",
		map[string]string{"Origin": "https://evil.example"})
	if rec.Code != 403 || errorCodeOf(t, decodeCLI(t, rec)) != "origin_forbidden" {
		t.Fatalf("origin should be forbidden: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("origin rejection must not carry CORS header: %q", got)
	}
}

func TestCLIRemoteAuthMatrix(t *testing.T) {
	const token = "0123456789abcdef"
	app := newCLIApp(cli.Config{Enabled: true, RemoteEnabled: true, RemoteToken: token, Profile: "dev"})
	h := app.Handler()

	if rec := serveApp(t, h, http.MethodGet, "/cli/v1/status", "127.0.0.1:40000", "", nil); rec.Code != 200 {
		t.Fatalf("loopback should 200, got %d", rec.Code)
	}
	// Non-loopback without Authorization -> 401 unauthorized.
	rec := serveApp(t, h, http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "", nil)
	if rec.Code != 401 || errorCodeOf(t, decodeCLI(t, rec)) != "unauthorized" {
		t.Fatalf("non-loopback no token: %d %s", rec.Code, rec.Body.String())
	}
	// Non-loopback with wrong token -> 403 forbidden.
	rec = serveApp(t, h, http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "",
		map[string]string{"Authorization": "Bearer wrong-token-1234567890"})
	if rec.Code != 403 || errorCodeOf(t, decodeCLI(t, rec)) != "forbidden" {
		t.Fatalf("wrong token: %d %s", rec.Code, rec.Body.String())
	}
	// Non-loopback with correct token -> 200.
	rec = serveApp(t, h, http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "",
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != 200 || decodeCLI(t, rec)["ok"] != true {
		t.Fatalf("correct token: %d %s", rec.Code, rec.Body.String())
	}
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "192.0.2.10:5555", `{"command":"health"}`,
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != 200 {
		t.Fatalf("remote invoke with token: %d %s", rec.Code, rec.Body.String())
	}
	// X-Forwarded-For spoof cannot make non-loopback local.
	rec = serveApp(t, h, http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "",
		map[string]string{"X-Forwarded-For": "127.0.0.1"})
	if rec.Code != 401 || errorCodeOf(t, decodeCLI(t, rec)) != "unauthorized" {
		t.Fatalf("xff spoof should stay unauthorized: %d %s", rec.Code, rec.Body.String())
	}
	// Origin forbidden even with valid token.
	rec = serveApp(t, h, http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "",
		map[string]string{"Authorization": "Bearer " + token, "Origin": "http://localhost:5173"})
	if rec.Code != 403 || errorCodeOf(t, decodeCLI(t, rec)) != "origin_forbidden" {
		t.Fatalf("origin with token: %d %s", rec.Code, rec.Body.String())
	}
	// Remote disabled server denies non-loopback even with valid token.
	off := newCLIApp(cli.Config{Enabled: true, RemoteEnabled: false, RemoteToken: token, Profile: "dev"})
	rec = serveApp(t, off.Handler(), http.MethodGet, "/cli/v1/status", "192.0.2.10:5555", "",
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != 403 || errorCodeOf(t, decodeCLI(t, rec)) != "forbidden" {
		t.Fatalf("remote disabled should 403: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCLIDisabledKeepsBusinessEndpoints(t *testing.T) {
	app := newCLIApp(cli.Config{Enabled: false, Profile: "prod"})
	h := app.Handler()
	rec := serveApp(t, h, http.MethodGet, "/cli/v1/status", "127.0.0.1:40000", "", nil)
	m := decodeCLI(t, rec)
	if rec.Code != 403 || errorCodeOf(t, m) != "cli_disabled" {
		t.Fatalf("disabled status: %d %s", rec.Code, rec.Body.String())
	}
	wantMsg := "CLI 控制面未启用（生产默认关闭；可用 -cli on 或 DINGDONG_CLI=1 显式开启）"
	if m["error"].(map[string]any)["message"] != wantMsg {
		t.Fatalf("disabled message = %v", m["error"])
	}
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"health"}`, nil)
	if rec.Code != 403 || errorCodeOf(t, decodeCLI(t, rec)) != "cli_disabled" {
		t.Fatalf("disabled invoke: %d %s", rec.Code, rec.Body.String())
	}
	rec = serveApp(t, h, http.MethodGet, "/api/v1/health", "127.0.0.1:40000", "", nil)
	if rec.Code != 200 || decodeCLI(t, rec)["ok"] != true {
		t.Fatalf("business health must stay 200: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("business CORS header missing: %v", rec.Header())
	}
}

func TestCLIRecordsMiddlewareAndReset(t *testing.T) {
	app := newCLIApp(cli.Config{Enabled: true, Profile: "dev"})
	h := app.Handler()

	if rec := serveApp(t, h, http.MethodGet, "/api/v1/health", "127.0.0.1:40000", "", nil); rec.Code != 200 {
		t.Fatalf("health failed: %d", rec.Code)
	}
	if rec := serveApp(t, h, http.MethodPost, "/api/v1/echo", "127.0.0.1:40000", "hello", nil); rec.Code != 200 {
		t.Fatalf("echo failed: %d", rec.Code)
	}
	if rec := serveApp(t, h, http.MethodGet, "/api/v1/status/418", "127.0.0.1:40000", "", nil); rec.Code != 418 {
		t.Fatalf("status/418 failed: %d", rec.Code)
	}

	rec := serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"records"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("records invoke failed: %d %s", rec.Code, rec.Body.String())
	}
	res := decodeCLI(t, rec)["result"].(map[string]any)
	records := res["records"].([]any)
	if res["count"] != float64(3) || res["total"] != float64(3) || len(records) != 3 {
		t.Fatalf("records should contain 3 business calls (not CLI), got %v", res)
	}
	first := records[0].(map[string]any)
	last := records[2].(map[string]any)
	if first["method"] != "GET" || first["path"] != "/api/v1/health" || first["status"] != float64(200) {
		t.Fatalf("first record wrong: %v", first)
	}
	if last["method"] != "GET" || last["path"] != "/api/v1/status/418" || last["status"] != float64(418) {
		t.Fatalf("last record wrong: %v", last)
	}
	for _, r := range records {
		rm := r.(map[string]any)
		if ts, _ := rm["timestamp"].(string); ts == "" {
			t.Fatalf("record missing timestamp: %v", rm)
		}
		if dur, ok := rm["durationMs"].(float64); !ok || dur < 0 {
			t.Fatalf("record bad durationMs: %v", rm)
		}
		if strings.HasPrefix(rm["path"].(string), "/cli") {
			t.Fatalf("CLI call must not be recorded: %v", rm)
		}
		if _, hasBody := rm["body"]; hasBody {
			t.Fatalf("record must not contain body: %v", rm)
		}
	}

	// limit returns latest N
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"records","args":{"limit":1}}`, nil)
	res = decodeCLI(t, rec)["result"].(map[string]any)
	records = res["records"].([]any)
	if res["count"] != float64(1) || len(records) != 1 || records[0].(map[string]any)["path"] != "/api/v1/status/418" {
		t.Fatalf("records limit wrong: %v", res)
	}

	// reset then empty
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"records_reset"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("records_reset failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = serveApp(t, h, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:40000", `{"command":"records"}`, nil)
	res = decodeCLI(t, rec)["result"].(map[string]any)
	records, ok := res["records"].([]any)
	if res["count"] != float64(0) || res["total"] != float64(0) || !ok || len(records) != 0 {
		t.Fatalf("records after reset should be empty array: %v", res)
	}
}

func TestCLIAvailableOnTLSHandler(t *testing.T) {
	app := newCLIApp(cli.Config{Enabled: true, Profile: "dev"})
	srv := httptest.NewTLSServer(app.Handler())
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(srv.URL + "/cli/v1/status")
	if err != nil {
		t.Fatalf("TLS CLI request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("TLS CLI status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("TLS CLI must not expose CORS: %q", got)
	}
}
