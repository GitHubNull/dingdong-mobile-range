package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runClient(t *testing.T, args []string, stdin string, env map[string]string) (int, string, string) {
	t.Helper()
	for _, k := range []string{"DINGDONG_CLI_ENDPOINT", "DINGDONG_CLI_TOKEN", "DINGDONG_CLI_TOKEN_FILE"} {
		t.Setenv(k, env[k])
	}
	var out, errBuf bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func mustJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return m
}

func errCode(t *testing.T, s string) string {
	t.Helper()
	m := mustJSON(t, s)
	errObj, _ := m["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

func TestParseMixedFlags(t *testing.T) {
	var opts clientOptions
	var argsVal string
	fs := newClientFlagSet("t", &opts, func(fs *flag.FlagSet) {
		fs.StringVar(&argsVal, "args", "", "")
	})
	pos, err := parseMixedFlags(fs, []string{"health", "--endpoint", "http://x:1", "--pretty", `--args={"a":1}`, "-timeout-ms", "500", "extra"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 2 || pos[0] != "health" || pos[1] != "extra" {
		t.Fatalf("positional = %v", pos)
	}
	if opts.endpoint != "http://x:1" || !opts.pretty || opts.timeoutMs != 500 || argsVal != `{"a":1}` {
		t.Fatalf("parsed opts wrong: %+v args=%q", opts, argsVal)
	}
	if _, err := parseMixedFlags(fs, []string{"--endpoint"}); err == nil {
		t.Fatal("missing flag value should error")
	}
	if _, err := parseMixedFlags(fs, []string{"--nope"}); err == nil {
		t.Fatal("unknown flag should error")
	}
	var opts2 clientOptions
	fs2 := newClientFlagSet("t2", &opts2, nil)
	pos, err = parseMixedFlags(fs2, []string{"--", "--not-a-flag"})
	if err != nil || len(pos) != 1 || pos[0] != "--not-a-flag" {
		t.Fatalf("-- terminator failed: %v %v", pos, err)
	}
}

func TestIsSubcommand(t *testing.T) {
	for _, sub := range []string{
		"doctor", "info", "status", "scenarios", "records",
		"records_reset", "request", "invoke", "token", "help",
	} {
		if !IsSubcommand(sub) {
			t.Errorf("expected subcommand %q", sub)
		}
	}
	if IsSubcommand("serve") || IsSubcommand("--help") || IsSubcommand("") {
		t.Fatal("unexpected subcommand accepted")
	}
}

func TestTokenHelpAndArgErrors(t *testing.T) {
	code, out, errOut := runClient(t, []string{"nope"}, "", nil)
	if code != 2 || out != "" || errCode(t, errOut) != "unknown_command" {
		t.Fatalf("unknown subcommand: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runClient(t, []string{"token"}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("token failed: code=%d err=%q", code, errOut)
	}
	m := mustJSON(t, out)
	tok, _ := m["token"].(string)
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if m["ok"] != true || err != nil || len(raw) != TokenBytes || len(tok) != 43 {
		t.Fatalf("bad token output: %q", out)
	}
	if !strings.HasSuffix(out, "\n") || strings.Contains(out, "\n  ") {
		t.Fatalf("compact output should be single line: %q", out)
	}

	code, out, _ = runClient(t, []string{"token", "--pretty"}, "", nil)
	if code != 0 || !strings.Contains(out, "\n  \"") {
		t.Fatalf("pretty output not indented: %q", out)
	}

	code, out, errOut = runClient(t, []string{"help"}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("help failed: %d %q", code, errOut)
	}
	hm := mustJSON(t, out)
	subs, _ := hm["subcommands"].([]any)
	if hm["ok"] != true || len(subs) != len(knownSubcommands) {
		t.Fatalf("bad help output: %q", out)
	}

	code, out, errOut = runClient(t, []string{"status", "--bogus"}, "", nil)
	if code != 2 || out != "" || errCode(t, errOut) != "bad_request" {
		t.Fatalf("unknown flag: code=%d out=%q err=%q", code, out, errOut)
	}

	code, _, errOut = runClient(t, []string{"status", "--timeout-ms", "0", "--endpoint", "http://127.0.0.1:1"}, "", nil)
	if code != 2 || errCode(t, errOut) != "bad_request" {
		t.Fatalf("bad timeout: code=%d err=%q", code, errOut)
	}

	code, _, errOut = runClient(t, []string{"status", "--endpoint", "ftp://example.com"}, "", nil)
	if code != 2 || errCode(t, errOut) != "bad_request" {
		t.Fatalf("bad endpoint: code=%d err=%q", code, errOut)
	}

	code, _, errOut = runClient(t, []string{"status", "extra"}, "", nil)
	if code != 2 || errCode(t, errOut) != "bad_request" {
		t.Fatalf("unexpected positional: code=%d err=%q", code, errOut)
	}
}

func TestStatusInvokeAndRecordsCommands(t *testing.T) {
	var lastAuth, lastBody, lastPath, lastMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		lastPath = r.URL.Path
		lastMethod = r.Method
		raw, _ := io.ReadAll(r.Body)
		lastBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cli/v1/status":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"name":"dingdong-mobile-range","version":"0.1.0","profile":"dev","cliEnabled":true,"commands":["status","health"]}}`)
		case "/cli/v1/invoke":
			var req map[string]any
			_ = json.Unmarshal(raw, &req)
			resp, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"command": req["command"], "args": req["args"]}})
			_, _ = w.Write(resp)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"ok":false,"error":{"code":"not_found","message":"nope"}}`)
		}
	}))
	defer srv.Close()
	const tok = "tok-1234567890abcdef"
	const authHeader = "Bearer " + tok

	code, out, errOut := runClient(t, []string{"status", "-e", srv.URL, "--token", tok}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("status failed: code=%d err=%q", code, errOut)
	}
	if lastMethod != "GET" || lastPath != "/cli/v1/status" || lastAuth != authHeader {
		t.Fatalf("status request wrong: %s %s auth=%q", lastMethod, lastPath, lastAuth)
	}
	if m := mustJSON(t, out); m["ok"] != true || m["result"].(map[string]any)["name"] != "dingdong-mobile-range" {
		t.Fatalf("status output wrong: %q", out)
	}
	if strings.Contains(out, tok) || strings.Contains(errOut, tok) {
		t.Fatal("token leaked in output")
	}

	// invoke with flags after positional
	code, out, errOut = runClient(t, []string{"invoke", "health", "--args", `{"a":1}`, "--endpoint", srv.URL, "--token", tok}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("invoke failed: code=%d err=%q", code, errOut)
	}
	if lastAuth != authHeader {
		t.Fatalf("invoke auth = %q", lastAuth)
	}
	var invReq map[string]any
	if err := json.Unmarshal([]byte(lastBody), &invReq); err != nil {
		t.Fatal(err)
	}
	if invReq["command"] != "health" || invReq["args"].(map[string]any)["a"] != float64(1) {
		t.Fatalf("invoke body = %s", lastBody)
	}
	if m := mustJSON(t, out); m["result"].(map[string]any)["command"] != "health" {
		t.Fatalf("invoke output wrong: %q", out)
	}

	// invoke --args - reads stdin
	code, out, errOut = runClient(t, []string{"invoke", "records", "--args", "-", "--endpoint", srv.URL, "--token", tok}, `{"limit":2}`, nil)
	if code != 0 || errOut != "" {
		t.Fatalf("invoke stdin failed: %d %q", code, errOut)
	}
	if !strings.Contains(lastBody, `"limit":2`) {
		t.Fatalf("stdin args not forwarded: %s", lastBody)
	}

	// invoke --args @file
	argFile := filepath.Join(t.TempDir(), "args.json")
	if err := os.WriteFile(argFile, []byte(`{"x":"文件"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runClient(t, []string{"invoke", "scenarios", "--args", "@" + argFile, "--endpoint", srv.URL, "--token", tok}, "", nil)
	if code != 0 || errOut != "" || !strings.Contains(lastBody, `"x":"文件"`) {
		t.Fatalf("invoke @file failed: %d %q body=%s", code, errOut, lastBody)
	}

	// records --limit
	code, out, errOut = runClient(t, []string{"records", "--limit", "5", "--endpoint", srv.URL, "--token", tok}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("records failed: %d %q", code, errOut)
	}
	if !strings.Contains(lastBody, `"command":"records"`) || !strings.Contains(lastBody, `"limit":5`) {
		t.Fatalf("records body = %s", lastBody)
	}
	if m := mustJSON(t, out); m["result"].(map[string]any)["command"] != "records" {
		t.Fatalf("records output = %q", out)
	}

	// records_reset and scenarios
	for _, sub := range []string{"records_reset", "scenarios"} {
		code, _, errOut = runClient(t, []string{sub, "--endpoint", srv.URL, "--token", tok}, "", nil)
		if code != 0 || errOut != "" || !strings.Contains(lastBody, `"command":"`+sub+`"`) {
			t.Fatalf("%s failed: %d %q body=%s", sub, code, errOut, lastBody)
		}
	}

	// env endpoint + env token
	code, _, errOut = runClient(t, []string{"status"}, "", map[string]string{
		"DINGDONG_CLI_ENDPOINT": srv.URL,
		"DINGDONG_CLI_TOKEN":    "env-token-1234567890",
	})
	if code != 0 || errOut != "" || lastAuth != "Bearer env-token-1234567890" {
		t.Fatalf("env endpoint/token failed: %d %q auth=%q", code, errOut, lastAuth)
	}

	// --token-file overrides env token; env token file fallback
	tokFile := filepath.Join(t.TempDir(), "token.txt")
	if err := os.WriteFile(tokFile, []byte("file-token-1234567890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runClient(t, []string{"status", "--endpoint", srv.URL, "--token-file", tokFile}, "", map[string]string{
		"DINGDONG_CLI_TOKEN": "env-token-1234567890",
	})
	if code != 0 || errOut != "" || lastAuth != "Bearer file-token-1234567890" {
		t.Fatalf("token-file priority failed: %d %q auth=%q", code, errOut, lastAuth)
	}
	code, _, errOut = runClient(t, []string{"status", "--endpoint", srv.URL}, "", map[string]string{
		"DINGDONG_CLI_TOKEN_FILE": tokFile,
	})
	if code != 0 || errOut != "" || lastAuth != "Bearer file-token-1234567890" {
		t.Fatalf("env token-file failed: %d %q auth=%q", code, errOut, lastAuth)
	}
}

func TestRequestCommand(t *testing.T) {
	var gotMethod, gotPath, gotBody, gotCT, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotCT, gotAuth = r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/status/418" {
			w.WriteHeader(418)
			_, _ = io.WriteString(w, `{"ok":false,"status":418}`)
			return
		}
		resp, _ := json.Marshal(map[string]any{"ok": true, "method": r.Method, "body": string(raw)})
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	code, out, errOut := runClient(t, []string{
		"request", "POST", "/api/v1/echo?x=1", "--json", `{"hello":"世界"}`,
		"--endpoint", srv.URL, "--token", "should-not-be-sent",
	}, "", nil)
	if code != 0 || errOut != "" {
		t.Fatalf("request failed: %d %q", code, errOut)
	}
	if gotMethod != "POST" || gotPath != "/api/v1/echo?x=1" || gotBody != `{"hello":"世界"}` ||
		gotCT != "application/json" || gotAuth != "" {
		t.Fatalf("request wire mismatch: method=%s path=%s ct=%s auth=%q body=%s", gotMethod, gotPath, gotCT, gotAuth, gotBody)
	}
	m := mustJSON(t, out)
	res := m["result"].(map[string]any)
	if m["ok"] != true || res["status"] != float64(200) || res["json"].(map[string]any)["method"] != "POST" {
		t.Fatalf("request output wrong: %q", out)
	}

	// --data @file
	dataFile := filepath.Join(t.TempDir(), "data.txt")
	if err := os.WriteFile(dataFile, []byte("a=1&b=2"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runClient(t, []string{"request", "PUT", "/api/v1/echo", "--data", "@" + dataFile, "--endpoint", srv.URL}, "", nil)
	if code != 0 || errOut != "" || gotMethod != "PUT" || gotBody != "a=1&b=2" || gotCT != "" {
		t.Fatalf("request data @file failed: %d %q method=%s body=%q ct=%q", code, errOut, gotMethod, gotBody, gotCT)
	}

	// --data literal
	code, _, _ = runClient(t, []string{"request", "PATCH", "/api/v1/echo", "--data", "raw-data", "--endpoint", srv.URL}, "", nil)
	if code != 0 || gotMethod != "PATCH" || gotBody != "raw-data" {
		t.Fatalf("request data literal failed: %d method=%s body=%q", code, gotMethod, gotBody)
	}

	// non-2xx HTTP response is still a successful request command
	code, out, errOut = runClient(t, []string{"request", "GET", "/api/v1/status/418", "--endpoint", srv.URL}, "", nil)
	if code != 0 || errOut != "" || mustJSON(t, out)["result"].(map[string]any)["status"] != float64(418) {
		t.Fatalf("request 418 failed: %d %q %q", code, out, errOut)
	}

	// argument validation
	badCases := [][]string{
		{"request", "GET"},
		{"request", "GET", "api/v1/health", "--endpoint", srv.URL},
		{"request", "POST", "/api/v1/echo", "--json", `{bad`, "--endpoint", srv.URL},
		{"request", "POST", "/api/v1/echo", "--json", `{}`, "--data", "x", "--endpoint", srv.URL},
		{"request", "POST", "/api/v1/echo", "--data", "@" + filepath.Join(t.TempDir(), "missing"), "--endpoint", srv.URL},
	}
	for _, args := range badCases {
		code, out, errOut := runClient(t, args, "", nil)
		if code != 2 || out != "" || errCode(t, errOut) != "bad_request" {
			t.Fatalf("args %v should exit 2 bad_request: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func TestInvokeArgValidation(t *testing.T) {
	badCases := [][]string{
		{"invoke"},
		{"invoke", "health", "extra"},
		{"invoke", "health", "--args", `{bad`},
		{"invoke", "health", "--args", `[1,2]`},
		{"invoke", "health", "--args", `null`},
		{"records", "--limit", "-1"},
	}
	for _, args := range badCases {
		code, out, errOut := runClient(t, args, "", nil)
		if code != 2 || out != "" || errCode(t, errOut) != "bad_request" {
			t.Fatalf("args %v should exit 2 bad_request: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func TestErrorExitCodes(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		args     []string
		wantExit int
		wantCode string
	}{
		{"401 unauthorized", 401, `{"ok":false,"error":{"code":"unauthorized","message":"need token"}}`, []string{"status"}, 3, "unauthorized"},
		{"403 forbidden", 403, `{"ok":false,"error":{"code":"forbidden","message":"bad token"}}`, []string{"status"}, 3, "forbidden"},
		{"403 cli_disabled", 403, `{"ok":false,"error":{"code":"cli_disabled","message":"off"}}`, []string{"status"}, 3, "cli_disabled"},
		{"403 origin_forbidden", 403, `{"ok":false,"error":{"code":"origin_forbidden","message":"origin"}}`, []string{"status"}, 3, "origin_forbidden"},
		{"404 unknown_command", 404, `{"ok":false,"error":{"code":"unknown_command","message":"?"}}`, []string{"invoke", "bogus"}, 2, "unknown_command"},
		{"400 bad_request", 400, `{"ok":false,"error":{"code":"bad_request","message":"bad"}}`, []string{"status"}, 2, "bad_request"},
		{"422 command_failed", 422, `{"ok":false,"error":{"code":"command_failed","message":"fail"}}`, []string{"invoke", "x"}, 1, "command_failed"},
		{"500 generic", 500, `oops`, []string{"status"}, 1, "http_500"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			args := append(append([]string(nil), tc.args...), "--endpoint", srv.URL)
			code, out, errOut := runClient(t, args, "", nil)
			if code != tc.wantExit || out != "" || errCode(t, errOut) != tc.wantCode {
				t.Fatalf("code=%d want=%d out=%q err=%q wantCode=%s", code, tc.wantExit, out, errOut, tc.wantCode)
			}
		})
	}

	// connection refused
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	code, out, errOut := runClient(t, []string{"status", "--endpoint", "http://" + addr, "--timeout-ms", "500"}, "", nil)
	if code != 4 || out != "" {
		t.Fatalf("connection refused: code=%d out=%q err=%q", code, out, errOut)
	}
	if c := errCode(t, errOut); c != "connection_failed" && c != "timeout" {
		t.Fatalf("unexpected transport code %q", c)
	}

	// timeout
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	code, out, errOut = runClient(t, []string{"status", "--endpoint", slow.URL, "--timeout-ms", "50"}, "", nil)
	if code != 4 || out != "" || errCode(t, errOut) != "timeout" {
		t.Fatalf("timeout: code=%d out=%q err=%q", code, out, errOut)
	}
}
