package cli

import (
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRange struct {
	version     string
	disabled    bool
	requireAuth bool
	token       string
	healthAuth  string
}

func (f *fakeRange) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/health" {
			f.healthAuth = r.Header.Get("Authorization")
			_, _ = io.WriteString(w, `{"ok":true,"service":"dingdong-mobile-range","version":"`+f.version+`","time":"2026-12-26T00:00:00Z"}`)
			return
		}
		if f.disabled && strings.HasPrefix(r.URL.Path, "/cli/") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"ok":false,"error":{"code":"cli_disabled","message":"CLI 控制面未启用（生产默认关闭；可用 -cli on 或 DINGDONG_CLI=1 显式开启）"}}`)
			return
		}
		if f.requireAuth && r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"ok":false,"error":{"code":"unauthorized","message":"need token"}}`)
			return
		}
		switch r.URL.Path {
		case "/cli/v1/status":
			resp, _ := json.Marshal(map[string]any{
				"ok": true,
				"result": map[string]any{
					"name": "dingdong-mobile-range", "version": f.version, "profile": "dev",
					"cliEnabled": true, "commands": []string{"status", "health", "scenarios", "records", "records_reset"},
				},
			})
			_, _ = w.Write(resp)
		case "/cli/v1/invoke":
			raw, _ := io.ReadAll(r.Body)
			var req struct {
				Command string `json:"command"`
			}
			_ = json.Unmarshal(raw, &req)
			var result any
			switch req.Command {
			case "health":
				result = map[string]any{"ok": true, "service": "dingdong-mobile-range", "version": f.version, "time": "2026-12-26T00:00:00Z"}
			case "scenarios":
				result = map[string]any{"ok": true, "scenarios": []map[string]any{
					{"id": "health", "category": "基础HTTP", "method": "GET", "path": "/api/v1/health"},
					{"id": "echo", "category": "基础HTTP", "method": "POST", "path": "/api/v1/echo"},
					{"id": "ws_echo", "category": "WebSocket", "method": "GET", "path": "/ws/echo"},
				}}
			default:
				result = map[string]any{"command": req.Command}
			}
			resp, _ := json.Marshal(map[string]any{"ok": true, "result": result})
			_, _ = w.Write(resp)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"ok":false,"error":{"code":"not_found","message":"nope"}}`)
		}
	})
}

func TestInfoCommand(t *testing.T) {
	fake := &fakeRange{version: "0.1.0"}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	code, out, errOut := runClient(t, []string{"info", "--endpoint", srv.URL, "--token", "tok-1234567890abcdef"}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("info failed: code=%d err=%q", code, errOut)
	}
	m := mustJSON(t, out)
	if m["ok"] != true {
		t.Fatalf("info ok false: %q", out)
	}
	res := m["result"].(map[string]any)
	if res["endpoint"] != srv.URL {
		t.Fatalf("info endpoint = %v", res["endpoint"])
	}
	if res["status"].(map[string]any)["version"] != "0.1.0" {
		t.Fatalf("info status = %v", res["status"])
	}
	if res["health"].(map[string]any)["service"] != "dingdong-mobile-range" {
		t.Fatalf("info health = %v", res["health"])
	}
	sc := res["scenarios"].(map[string]any)
	if sc["count"] != float64(3) {
		t.Fatalf("info scenarios count = %v", sc["count"])
	}
	cats := sc["categories"].([]any)
	if len(cats) != 2 || cats[0] != "基础HTTP" || cats[1] != "WebSocket" {
		t.Fatalf("info categories = %v", cats)
	}
	if ids := sc["ids"].([]any); len(ids) != 3 || ids[2] != "ws_echo" {
		t.Fatalf("info ids = %v", ids)
	}
	if fake.healthAuth != "" {
		t.Fatalf("token must not be sent to /api/v1/health, got %q", fake.healthAuth)
	}
}

func TestDoctorCommand(t *testing.T) {
	fake := &fakeRange{version: "0.1.0"}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	code, out, errOut := runClient(t, []string{"doctor", "--endpoint", srv.URL}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("doctor failed: code=%d err=%q", code, errOut)
	}
	m := mustJSON(t, out)
	res := m["result"].(map[string]any)
	if m["ok"] != true || res["name"] != "dingdong-mobile-range" || res["version"] != "0.1.0" ||
		res["profile"] != "dev" || res["cliEnabled"] != true {
		t.Fatalf("doctor result wrong: %q", out)
	}
	checks := res["checks"].([]any)
	if len(checks) != 4 {
		t.Fatalf("doctor checks = %v", checks)
	}
	for _, c := range checks {
		if c.(map[string]any)["ok"] != true {
			t.Fatalf("doctor check failed: %v", c)
		}
	}

	// auth required without token -> exit 3
	authFake := &fakeRange{version: "0.1.0", requireAuth: true, token: "tok-1234567890abcdef"}
	authSrv := httptest.NewServer(authFake.handler())
	defer authSrv.Close()
	code, out, errOut = runClient(t, []string{"doctor", "--endpoint", authSrv.URL}, "", nil)
	if code != 3 || out != "" || errCode(t, errOut) != "unauthorized" {
		t.Fatalf("doctor no token: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runClient(t, []string{"doctor", "--endpoint", authSrv.URL, "--token", "tok-1234567890abcdef"}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("doctor with token failed: %d %q", code, errOut)
	}

	// disabled -> exit 3 cli_disabled
	disabledFake := &fakeRange{version: "0.1.0", disabled: true}
	disabledSrv := httptest.NewServer(disabledFake.handler())
	defer disabledSrv.Close()
	code, out, errOut = runClient(t, []string{"doctor", "--endpoint", disabledSrv.URL}, "", nil)
	if code != 3 || out != "" || errCode(t, errOut) != "cli_disabled" {
		t.Fatalf("doctor disabled: code=%d out=%q err=%q", code, out, errOut)
	}

	// version mismatch -> exit 1
	custom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/health" {
			_, _ = io.WriteString(w, `{"ok":true,"service":"dingdong-mobile-range","version":"0.1.0"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"name":"dingdong-mobile-range","version":"9.9.9","profile":"dev","cliEnabled":true,"commands":["status"]}}`)
	}))
	defer custom.Close()
	code, out, errOut = runClient(t, []string{"doctor", "--endpoint", custom.URL}, "", nil)
	if code != 1 || out != "" || errCode(t, errOut) != "version_mismatch" {
		t.Fatalf("doctor mismatch: code=%d out=%q err=%q", code, out, errOut)
	}

	// connection refused -> exit 4
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	code, _, errOut = runClient(t, []string{"doctor", "--endpoint", "http://" + addr, "--timeout-ms", "300"}, "", nil)
	if code != 4 {
		t.Fatalf("doctor refused: code=%d err=%q", code, errOut)
	}
}

func TestTLSClientOptions(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"name":"dingdong-mobile-range","version":"0.1.0","profile":"dev","cliEnabled":true,"commands":["status"]}}`)
	}))
	defer srv.Close()

	// --insecure succeeds
	code, out, errOut := runClient(t, []string{"status", "--endpoint", srv.URL, "--insecure"}, "", nil)
	if code != 0 || errOut != "" || mustJSON(t, out)["ok"] != true {
		t.Fatalf("insecure TLS failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// --ca succeeds
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runClient(t, []string{"status", "--endpoint", srv.URL, "--ca", caFile}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("--ca TLS failed: code=%d err=%q", code, errOut)
	}

	// default verification fails -> exit 4
	code, out, errOut = runClient(t, []string{"status", "--endpoint", srv.URL}, "", nil)
	if code != 4 || out != "" || errCode(t, errOut) != "connection_failed" {
		t.Fatalf("untrusted TLS should fail exit 4: code=%d out=%q err=%q", code, out, errOut)
	}

	// client-cert without key / missing ca -> exit 2
	code, _, errOut = runClient(t, []string{"status", "--endpoint", srv.URL, "--client-cert", caFile}, "", nil)
	if code != 2 || errCode(t, errOut) != "bad_request" {
		t.Fatalf("client-cert alone should exit 2: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runClient(t, []string{"status", "--endpoint", srv.URL, "--ca", filepath.Join(t.TempDir(), "none.pem")}, "", nil)
	if code != 2 || errCode(t, errOut) != "bad_request" {
		t.Fatalf("missing ca file should exit 2: code=%d err=%q", code, errOut)
	}
}
