package cli

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecordRingCapacityWrapLimitReset(t *testing.T) {
	ring := NewRecordRing(3)
	if ring.Capacity() != 3 || ring.Count() != 0 {
		t.Fatalf("bad initial ring: cap=%d count=%d", ring.Capacity(), ring.Count())
	}
	if got := ring.List(0); got == nil || len(got) != 0 {
		t.Fatalf("empty list should be non-nil empty: %#v", got)
	}
	for i := 1; i <= 5; i++ {
		ring.Add(Record{Method: "GET", Path: "/req/" + string(rune('0'+i)), Status: 200})
	}
	if ring.Count() != 3 {
		t.Fatalf("count after wrap = %d, want 3", ring.Count())
	}
	all := ring.List(0)
	if len(all) != 3 || all[0].Path != "/req/3" || all[2].Path != "/req/5" {
		t.Fatalf("wrapped order wrong: %+v", all)
	}
	last2 := ring.List(2)
	if len(last2) != 2 || last2[0].Path != "/req/4" || last2[1].Path != "/req/5" {
		t.Fatalf("limit order wrong: %+v", last2)
	}
	if cleared := ring.Reset(); cleared != 3 {
		t.Fatalf("cleared = %d, want 3", cleared)
	}
	if ring.Count() != 0 || len(ring.List(0)) != 0 {
		t.Fatal("ring not empty after reset")
	}
}

func newTestCLIServer(t *testing.T, cfg Config, logBuf *bytes.Buffer) (*Server, *RecordRing) {
	t.Helper()
	ring := NewRecordRing(DefaultRecordCapacity)
	logger := log.New(logBuf, "", 0)
	srv := NewServer(cfg, ServerOptions{
		Name:    "dingdong-mobile-range",
		Version: "0.1.0",
		Records: ring,
		Commands: map[string]CommandFunc{
			"health": func(map[string]any) (any, *CommandError) {
				return map[string]any{"ok": true, "service": "dingdong-mobile-range", "version": "0.1.0"}, nil
			},
			"scenarios": func(map[string]any) (any, *CommandError) {
				return map[string]any{"ok": true, "scenarios": []any{map[string]any{"id": "health"}}}, nil
			},
			"fail": func(map[string]any) (any, *CommandError) {
				return nil, commandFailed("boom")
			},
		},
		Logger: logger,
	})
	return srv, ring
}

func doCLIRequest(t *testing.T, h http.Handler, method, path, remote, body string, headers map[string]string) *httptest.ResponseRecorder {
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

func decodeCLIResp(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestServerStatusAndInvokeBuiltins(t *testing.T) {
	var logBuf bytes.Buffer
	srv, ring := newTestCLIServer(t, Config{Enabled: true, Profile: "dev"}, &logBuf)

	rec := doCLIRequest(t, srv, http.MethodGet, "/cli/v1/status", "127.0.0.1:4000", "", nil)
	if rec.Code != 200 {
		t.Fatalf("status code = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CLI must not send CORS header, got %q", got)
	}
	m := decodeCLIResp(t, rec)
	result := m["result"].(map[string]any)
	if result["name"] != "dingdong-mobile-range" || result["version"] != "0.1.0" ||
		result["profile"] != "dev" || result["cliEnabled"] != true {
		t.Fatalf("bad status result: %v", result)
	}
	cmds, _ := result["commands"].([]any)
	joined := ""
	for _, c := range cmds {
		joined += c.(string) + ","
	}
	for _, want := range []string{"status", "health", "scenarios", "records", "records_reset"} {
		if !strings.Contains(joined, want+",") {
			t.Fatalf("status commands missing %s: %v", want, cmds)
		}
	}

	// health
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"health"}`, map[string]string{"Content-Type": "application/json"})
	m = decodeCLIResp(t, rec)
	if rec.Code != 200 || m["result"].(map[string]any)["service"] != "dingdong-mobile-range" {
		t.Fatalf("invoke health failed: %d %v", rec.Code, m)
	}
	// scenarios
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"scenarios","args":{}}`, nil)
	if rec.Code != 200 || len(decodeCLIResp(t, rec)["result"].(map[string]any)["scenarios"].([]any)) != 1 {
		t.Fatalf("invoke scenarios failed: %d %s", rec.Code, rec.Body.String())
	}
	// records from ring
	ring.Add(Record{Method: "GET", Path: "/api/v1/health", Status: 200})
	ring.Add(Record{Method: "POST", Path: "/api/v1/echo", Status: 200})
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"records","args":{"limit":1}}`, nil)
	res := decodeCLIResp(t, rec)["result"].(map[string]any)
	if rec.Code != 200 || res["count"] != float64(1) || res["total"] != float64(2) {
		t.Fatalf("records limit failed: %d %v", rec.Code, res)
	}
	recs := res["records"].([]any)
	if len(recs) != 1 || recs[0].(map[string]any)["path"] != "/api/v1/echo" {
		t.Fatalf("records limit content wrong: %v", recs)
	}
	// records bad limit
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"records","args":{"limit":-1}}`, nil)
	m = decodeCLIResp(t, rec)
	if rec.Code != 400 || m["error"].(map[string]any)["code"] != "bad_request" {
		t.Fatalf("negative limit should be bad_request: %d %v", rec.Code, m)
	}
	// records_reset
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"records_reset"}`, nil)
	if rec.Code != 200 || ring.Count() != 0 {
		t.Fatalf("records_reset failed: %d %s", rec.Code, rec.Body.String())
	}
	// unknown command
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"bogus","args":{"secret":"do-not-log"}}`, nil)
	m = decodeCLIResp(t, rec)
	if rec.Code != 404 || m["error"].(map[string]any)["code"] != "unknown_command" {
		t.Fatalf("unknown command failed: %d %v", rec.Code, m)
	}
	// command failed
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000",
		`{"command":"fail"}`, nil)
	m = decodeCLIResp(t, rec)
	if rec.Code != 422 || m["error"].(map[string]any)["code"] != "command_failed" {
		t.Fatalf("command_failed failed: %d %v", rec.Code, m)
	}
	// malformed JSON / missing command / wrong method
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000", `{bad`, nil)
	if rec.Code != 400 || decodeCLIResp(t, rec)["error"].(map[string]any)["code"] != "bad_request" {
		t.Fatalf("malformed json should 400: %d %s", rec.Code, rec.Body.String())
	}
	rec = doCLIRequest(t, srv, http.MethodPost, "/cli/v1/invoke", "127.0.0.1:4000", `{}`, nil)
	if rec.Code != 400 {
		t.Fatalf("missing command should 400: %d", rec.Code)
	}
	rec = doCLIRequest(t, srv, http.MethodGet, "/cli/v1/invoke", "127.0.0.1:4000", "", nil)
	if rec.Code != 405 {
		t.Fatalf("GET invoke should 405: %d", rec.Code)
	}

	// Audit logs must have command/source/ok/errorCode/durationMs and no args/token.
	logText := logBuf.String()
	for _, want := range []string{
		"cli_audit command=status source=local ok=true",
		"cli_audit command=health source=local ok=true",
		"cli_audit command=bogus source=local ok=false errorCode=unknown_command",
		"cli_audit command=fail source=local ok=false errorCode=command_failed",
		"durationMs=",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("audit log missing %q in:\n%s", want, logText)
		}
	}
	if strings.Contains(logText, "do-not-log") {
		t.Fatalf("audit log leaked args: %s", logText)
	}
}

func TestServerDisabledAndOriginAndAuthResponses(t *testing.T) {
	var logBuf bytes.Buffer
	disabled, _ := newTestCLIServer(t, Config{Enabled: false, Profile: "dev"}, &logBuf)
	rec := doCLIRequest(t, disabled, http.MethodGet, "/cli/v1/status", "127.0.0.1:4000", "", nil)
	m := decodeCLIResp(t, rec)
	if rec.Code != 403 || m["error"].(map[string]any)["code"] != "cli_disabled" {
		t.Fatalf("disabled should 403 cli_disabled: %d %v", rec.Code, m)
	}
	if !strings.Contains(logBuf.String(), "ok=false errorCode=cli_disabled") {
		t.Fatalf("rejected call must be audited: %s", logBuf.String())
	}

	const token = "0123456789abcdef"
	remote, _ := newTestCLIServer(t, Config{Enabled: true, RemoteEnabled: true, RemoteToken: token, Profile: "dev"}, &logBuf)
	// origin forbidden (loopback)
	rec = doCLIRequest(t, remote, http.MethodGet, "/cli/v1/status", "127.0.0.1:4000", "",
		map[string]string{"Origin": "http://evil.example"})
	m = decodeCLIResp(t, rec)
	if rec.Code != 403 || m["error"].(map[string]any)["code"] != "origin_forbidden" {
		t.Fatalf("origin should be forbidden: %d %v", rec.Code, m)
	}
	// non-loopback no auth
	rec = doCLIRequest(t, remote, http.MethodGet, "/cli/v1/status", "10.0.2.2:5000", "", nil)
	m = decodeCLIResp(t, rec)
	if rec.Code != 401 || m["error"].(map[string]any)["code"] != "unauthorized" {
		t.Fatalf("missing auth should 401: %d %v", rec.Code, m)
	}
	// wrong token
	rec = doCLIRequest(t, remote, http.MethodGet, "/cli/v1/status", "10.0.2.2:5000", "",
		map[string]string{"Authorization": "Bearer wrong-token-1234567890"})
	m = decodeCLIResp(t, rec)
	if rec.Code != 403 || m["error"].(map[string]any)["code"] != "forbidden" {
		t.Fatalf("wrong token should 403: %d %v", rec.Code, m)
	}
	// correct token
	rec = doCLIRequest(t, remote, http.MethodGet, "/cli/v1/status", "10.0.2.2:5000", "",
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != 200 {
		t.Fatalf("valid remote token should 200: %d %s", rec.Code, rec.Body.String())
	}
	// unknown CLI endpoint
	rec = doCLIRequest(t, remote, http.MethodGet, "/cli/v1/nope", "127.0.0.1:4000", "", nil)
	if rec.Code != 404 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unknown CLI path should 404 without CORS: %d %v", rec.Code, rec.Header())
	}
	// token must never be in logs
	if strings.Contains(logBuf.String(), token) {
		t.Fatalf("audit log leaked token")
	}
}
