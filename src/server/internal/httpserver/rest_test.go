package httpserver

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer() *httptest.Server {
	return httptest.NewServer(NewApp(false).Handler())
}

func getBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func decodeMap(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("unmarshal %q: %v", s, err)
	}
	return m
}

func TestHealthAndScenarios(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("status=%d ACAO=%q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("bad content-type %s", ct)
	}
	m := decodeMap(t, getBody(t, resp))
	if m["ok"] != true || m["service"] != "dingdong-mobile-range" || m["version"] != "0.1.0" {
		t.Fatalf("unexpected health: %v", m)
	}
	resp2, _ := http.Get(srv.URL + "/api/v1/scenarios")
	m2 := decodeMap(t, getBody(t, resp2))
	sc, ok := m2["scenarios"].([]any)
	if !ok || len(sc) < 25 {
		t.Fatalf("scenarios too few: %v", m2)
	}
}

func TestCORSAndPreflight(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/echo", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "Authorization,Content-Type")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("preflight status=%d hdrs=%v", resp.StatusCode, resp.Header)
	}
	if got := resp.Header.Get("Access-Control-Allow-Headers"); got != "Authorization,Content-Type" {
		t.Fatalf("allow headers = %q", got)
	}
	// Explicit OPTIONS without ACRM on echo returns 200 echo JSON.
	req2, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/echo?x=1", nil)
	resp2, _ := http.DefaultClient.Do(req2)
	m := decodeMap(t, getBody(t, resp2))
	if resp2.StatusCode != 200 || m["method"] != "OPTIONS" {
		t.Fatalf("echo OPTIONS status=%d body=%v", resp2.StatusCode, m)
	}
	resp3, _ := http.Get(srv.URL + "/api/v1/cors/restricted")
	resp3.Body.Close()
	if resp3.Header.Get("Access-Control-Allow-Origin") != "https://allowed.example" {
		t.Fatalf("restricted ACAO = %s", resp3.Header.Get("Access-Control-Allow-Origin"))
	}
}

func TestEchoAndJSONEndpoints(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/v1/echo?a=1&a=2", "text/plain", strings.NewReader("hello叮咚"))
	if err != nil {
		t.Fatal(err)
	}
	m := decodeMap(t, getBody(t, resp))
	if m["body_text"] != "hello叮咚" || m["body_size"] != float64(len("hello叮咚")) || m["raw_query"] != "a=1&a=2" {
		t.Fatalf("bad echo: %v", m)
	}
	tlsMap := m["tls"].(map[string]any)
	if tlsMap["enabled"] != false {
		t.Fatalf("expected tls disabled: %v", tlsMap)
	}
	// json/echo
	r2, _ := http.Post(srv.URL+"/api/v1/json/echo", "application/json", strings.NewReader(`{"b": 2, "a": 1}`))
	m2 := decodeMap(t, getBody(t, r2))
	if m2["canonical"] != `{"a":1,"b":2}` || m2["keys"] != float64(2) {
		t.Fatalf("bad json echo: %v", m2)
	}
	r3, _ := http.Post(srv.URL+"/api/v1/json/echo", "application/json", strings.NewReader(`{bad`))
	if r3.StatusCode != 400 {
		t.Fatalf("expected 400 got %d", r3.StatusCode)
	}
	me := decodeMap(t, getBody(t, r3))
	if me["error"].(map[string]any)["code"] != "INVALID_JSON" {
		t.Fatalf("expected INVALID_JSON got %v", me)
	}
	// deterministic json with target size
	r4, _ := http.Get(srv.URL + "/api/v1/json?size=8")
	s4 := getBody(t, r4)
	if len(s4) < 8000 || len(s4) > 8600 {
		t.Fatalf("size-padded json len=%d", len(s4))
	}
}

func TestCompressionAuthAndSign(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	tr := &http.Transport{DisableCompression: true}
	client := &http.Client{Transport: tr}
	gzResp, err := client.Get(srv.URL + "/api/v1/gzip?size=4")
	if err != nil {
		t.Fatal(err)
	}
	if gzResp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip encoding, got %q", gzResp.Header.Get("Content-Encoding"))
	}
	gzr, err := gzip.NewReader(gzResp.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	gzRaw, _ := io.ReadAll(gzr)
	gzResp.Body.Close()
	if decodeMap(t, string(gzRaw))["ok"] != true {
		t.Fatalf("gzip payload invalid JSON")
	}
	dResp, _ := client.Get(srv.URL + "/api/v1/deflate?size=4")
	if dResp.Header.Get("Content-Encoding") != "deflate" {
		t.Fatalf("deflate header missing")
	}
	zr, err := zlib.NewReader(dResp.Body)
	if err != nil {
		t.Fatalf("zlib reader: %v", err)
	}
	dec, _ := io.ReadAll(zr)
	dResp.Body.Close()
	if len(dec) < 4000 || decodeMap(t, string(dec))["ok"] != true {
		t.Fatalf("bad deflate payload len=%d", len(dec))
	}

	// Auth
	bResp, _ := http.Get(srv.URL + "/api/v1/auth/basic")
	if bResp.StatusCode != 401 || bResp.Header.Get("WWW-Authenticate") != `Basic realm="dd-range"` {
		t.Fatalf("basic 401 failed: %d %s", bResp.StatusCode, bResp.Header.Get("WWW-Authenticate"))
	}
	bResp.Body.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/auth/basic", nil)
	req.SetBasicAuth("admin", "range123")
	okResp, _ := http.DefaultClient.Do(req)
	if okResp.StatusCode != 200 {
		t.Fatalf("basic ok failed: %d", okResp.StatusCode)
	}
	okResp.Body.Close()

	// Header sign
	s1, _ := http.Get(srv.URL + "/api/v1/anti/header-sign")
	if s1.StatusCode != 403 {
		t.Fatalf("expected 403 for missing sign, got %d", s1.StatusCode)
	}
	s1.Body.Close()
	sreq, _ := http.NewRequest("GET", srv.URL+"/api/v1/anti/header-sign", nil)
	sreq.Header.Set("X-Range-Token", "tok123")
	sreq.Header.Set("X-Range-Sign", expectedSign("tok123"))
	s2, _ := http.DefaultClient.Do(sreq)
	sm := decodeMap(t, getBody(t, s2))
	if s2.StatusCode != 200 || sm["verified"] != true {
		t.Fatalf("sign verify failed: %v", sm)
	}
}

func TestRedirectStatusDownloadSSE(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	noRedirect := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	r, _ := noRedirect.Get(srv.URL + "/api/v1/redirect?n=3&to=/api/v1/health")
	r.Body.Close()
	if r.StatusCode != 302 || !strings.Contains(r.Header.Get("Location"), "n=2") {
		t.Fatalf("redirect step failed: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	bad, _ := noRedirect.Get(srv.URL + "/api/v1/redirect?to=//evil.example")
	bad.Body.Close()
	if bad.StatusCode != 400 {
		t.Fatalf("expected open redirect rejection 400, got %d", bad.StatusCode)
	}
	s204, _ := http.Get(srv.URL + "/api/v1/status/204")
	if s204.StatusCode != 204 || getBody(t, s204) != "" {
		t.Fatalf("204 status failed: %d", s204.StatusCode)
	}
	s418, _ := http.Get(srv.URL + "/api/v1/status/418")
	if s418.StatusCode != 418 || decodeMap(t, getBody(t, s418))["ok"] != false {
		t.Fatalf("418 status failed")
	}
	pngResp, _ := http.Get(srv.URL + "/api/v1/download?type=png")
	pngBytes, _ := io.ReadAll(pngResp.Body)
	pngResp.Body.Close()
	if !bytes.HasPrefix(pngBytes, []byte("\x89PNG\r\n\x1a\n")) || pngResp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("invalid PNG download")
	}
	if !strings.Contains(pngResp.Header.Get("Content-Disposition"), "attachment") || pngResp.Header.Get("X-Content-SHA256") == "" {
		t.Fatalf("missing download headers")
	}
	// SSE 3 frames
	sse, _ := http.Get(srv.URL + "/api/v1/sse?count=3&interval_ms=10")
	sseText := getBody(t, sse)
	if strings.Count(sseText, "event: tick") != 3 || sse.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("SSE frames mismatch: %q", sseText)
	}
}

func TestMultipartUploadAndProxyCheck(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("avatar", "test.txt")
	_, _ = fw.Write([]byte("dingdong-file-content"))
	_ = mw.WriteField("note", "hi")
	_ = mw.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/api/v1/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeMap(t, getBody(t, resp))
	files := m["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["size"] != float64(len("dingdong-file-content")) {
		t.Fatalf("upload mismatch: %v", m)
	}
	// proxy-check block
	preq, _ := http.NewRequest("GET", srv.URL+"/api/v1/anti/proxy-check?block=1", nil)
	preq.Header.Set("X-Forwarded-For", "1.2.3.4")
	presp, _ := http.DefaultClient.Do(preq)
	pm := decodeMap(t, getBody(t, presp))
	if presp.StatusCode != 403 || pm["error"].(map[string]any)["code"] != "PROXY_DETECTED" {
		t.Fatalf("proxy block failed: %d %v", presp.StatusCode, pm)
	}
	// UA check
	ureq, _ := http.NewRequest("GET", srv.URL+"/api/v1/anti/ua-check", nil)
	ureq.Header.Set("User-Agent", "DDRange/1.0")
	uresp, _ := http.DefaultClient.Do(ureq)
	uresp.Body.Close()
	if uresp.StatusCode != 200 {
		t.Fatalf("UA check with DDRange/ should pass, got %d", uresp.StatusCode)
	}
}
