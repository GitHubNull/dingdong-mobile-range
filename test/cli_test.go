package range_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func cliBinary() string {
	bin := os.Getenv("RANGE_SERVER_BIN")
	if bin == "" {
		bin = filepath.Join(repoRoot(), "tmp", "range-server-test")
	}
	return bin
}

func runCLIProc(t *testing.T, args ...string) (int, []byte, []byte) {
	t.Helper()
	cmd := exec.Command(cliBinary(), args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return code, out.Bytes(), errBuf.Bytes()
}

func decodeCLIJSON(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(b), &m); err != nil {
		t.Fatalf("decode %q: %v", string(b), err)
	}
	return m
}

func TestCLIStatusDoctorInfo(t *testing.T) {
	code, out, errOut := runCLIProc(t, "status", "--endpoint", testEnv.httpBase)
	if code != 0 || len(errOut) != 0 {
		t.Fatalf("status exit=%d err=%s", code, errOut)
	}
	m := decodeCLIJSON(t, out)
	res := m["result"].(map[string]any)
	if m["ok"] != true || res["name"] != "dingdong-mobile-range" || res["profile"] != "dev" || res["cliEnabled"] != true {
		t.Fatalf("bad status: %s", out)
	}
	if cmds := res["commands"].([]any); len(cmds) != 5 {
		t.Fatalf("commands = %v", cmds)
	}

	code, out, _ = runCLIProc(t, "doctor", "--endpoint", testEnv.httpBase)
	if code != 0 || decodeCLIJSON(t, out)["ok"] != true {
		t.Fatalf("doctor failed: exit=%d out=%s", code, out)
	}

	code, out, _ = runCLIProc(t, "info", "--endpoint", testEnv.httpBase)
	m = decodeCLIJSON(t, out)
	if code != 0 || m["ok"] != true {
		t.Fatalf("info failed: exit=%d out=%s", code, out)
	}
	infoRes := m["result"].(map[string]any)
	sc := infoRes["scenarios"].(map[string]any)
	if count, _ := sc["count"].(float64); count < 25 {
		t.Fatalf("info scenarios count = %v", sc["count"])
	}

	// CLI endpoint must not expose CORS header.
	_, hdr, body := doReq(t, "GET", testEnv.httpBase+"/cli/v1/status", nil, nil)
	if hdr.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("CLI response unexpectedly has CORS header: %v", hdr)
	}
	if decodeJSON(t, body)["ok"] != true {
		t.Fatalf("cli status via http failed: %s", body)
	}
}

func TestCLIInvokeRecordsAndRequest(t *testing.T) {
	code, _, errOut := runCLIProc(t, "records_reset", "--endpoint", testEnv.httpBase)
	if code != 0 {
		t.Fatalf("records_reset exit=%d err=%s", code, errOut)
	}
	code, out, errOut := runCLIProc(t, "invoke", "health", "--endpoint", testEnv.httpBase)
	if code != 0 || len(errOut) != 0 {
		t.Fatalf("invoke health exit=%d err=%s", code, errOut)
	}
	if res := decodeCLIJSON(t, out)["result"].(map[string]any); res["service"] != "dingdong-mobile-range" {
		t.Fatalf("bad invoke health: %s", out)
	}
	code, out, errOut = runCLIProc(t, "request", "GET", "/api/v1/health", "--endpoint", testEnv.httpBase)
	if code != 0 || len(errOut) != 0 {
		t.Fatalf("request failed: exit=%d err=%s", code, errOut)
	}
	if res := decodeCLIJSON(t, out)["result"].(map[string]any); res["status"] != float64(200) {
		t.Fatalf("request status wrong: %s", out)
	}
	// invoke itself must not be recorded; request business call must be recorded.
	code, out, _ = runCLIProc(t, "invoke", "records", "--endpoint", testEnv.httpBase)
	if code != 0 {
		t.Fatalf("invoke records exit=%d", code)
	}
	res := decodeCLIJSON(t, out)["result"].(map[string]any)
	records := res["records"].([]any)
	foundHealth := false
	for _, r := range records {
		rm := r.(map[string]any)
		if strings.HasPrefix(rm["path"].(string), "/cli/") {
			t.Fatalf("CLI call recorded: %v", rm)
		}
		if rm["method"] == "GET" && rm["path"] == "/api/v1/health" && rm["status"] == float64(200) {
			foundHealth = true
		}
	}
	if !foundHealth || res["count"].(float64) < 1 {
		t.Fatalf("health request not recorded: %v", res)
	}
	code, _, _ = runCLIProc(t, "records_reset", "--endpoint", testEnv.httpBase)
	if code != 0 {
		t.Fatalf("records_reset second exit=%d", code)
	}
	code, out, _ = runCLIProc(t, "invoke", "records", "--endpoint", testEnv.httpBase)
	if code != 0 {
		t.Fatalf("invoke records second exit=%d", code)
	}
	res = decodeCLIJSON(t, out)["result"].(map[string]any)
	if res["count"] != float64(0) {
		t.Fatalf("records not empty after reset: %v", res)
	}
}

func TestCLITokenAndValidation(t *testing.T) {
	code, out, errOut := runCLIProc(t, "token")
	if code != 0 || len(errOut) != 0 {
		t.Fatalf("token exit=%d err=%s", code, errOut)
	}
	m := decodeCLIJSON(t, out)
	tok, _ := m["token"].(string)
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if m["ok"] != true || err != nil || len(raw) != 32 || len(tok) != 43 {
		t.Fatalf("bad token output: %s", out)
	}

	// Server-side validation errors exit 2 with error to stderr.
	code, _, errOut = runCLIProc(t, "-cli-remote")
	if code != 2 || len(errOut) == 0 {
		t.Fatalf("explicit -cli-remote without token should exit 2: code=%d err=%s", code, errOut)
	}
	code, _, errOut = runCLIProc(t, "-cli", "bogus")
	if code != 2 || len(errOut) == 0 {
		t.Fatalf("invalid -cli should exit 2: code=%d err=%s", code, errOut)
	}
	// Client arg error exits 2 with JSON error on stderr, no stdout.
	code, out, errOut = runCLIProc(t, "status", "--bogus")
	if code != 2 || len(out) != 0 || decodeCLIJSON(t, errOut)["ok"] != false {
		t.Fatalf("unknown flag should exit 2 JSON error: code=%d out=%s err=%s", code, out, errOut)
	}
}
