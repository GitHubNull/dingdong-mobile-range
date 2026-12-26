package range_test

import (
	"bytes"
	"compress/zlib"
	"crypto/tls"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHealthScenariosAndH5(t *testing.T) {
	code, _, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/health", nil, nil)
	if code != 200 || decodeJSON(t, body)["ok"] != true {
		t.Fatalf("health 失败: %d %s", code, body)
	}
	code, _, body = doReq(t, "GET", testEnv.httpBase+"/api/v1/scenarios", nil, nil)
	if code != 200 || len(body) < 100 {
		t.Fatalf("scenarios 失败: %d", code)
	}
	for _, p := range []string{"/", "/index.html", "/assets/app.js", "/assets/style.css"} {
		code, _, _ = doReq(t, "GET", testEnv.httpBase+p, nil, nil)
		if code != 200 {
			t.Fatalf("H5 静态资源 %s 返回 %d", p, code)
		}
	}
}

func TestEchoBodySHA256(t *testing.T) {
	payload := []byte("叮咚 echo 测试 \x00\xff binary\nline2")
	code, _, body := doReq(t, "POST", testEnv.httpBase+"/api/v1/echo?a=1&b=2", payload, map[string]string{"X-Custom-Test": "yes"})
	if code != 200 {
		t.Fatalf("echo 状态 %d", code)
	}
	m := decodeJSON(t, body)
	if m["method"] != "POST" || m["body_sha256"] != sha256Hex(payload) {
		t.Fatalf("echo 摘要不匹配: %v", m)
	}
}

func TestJSONFormUploadDownload(t *testing.T) {
	code, _, _ := doReq(t, "POST", testEnv.httpBase+"/api/v1/json/echo", []byte("{bad"), nil)
	if code != 400 {
		t.Fatalf("非法 JSON 预期 400，实得 %d", code)
	}
	code, _, body := doReq(t, "POST", testEnv.httpBase+"/api/v1/json/echo", []byte(`{"hello":"叮咚","n":1}`), nil)
	if code != 200 || decodeJSON(t, body)["ok"] != true {
		t.Fatalf("json/echo 失败: %d %s", code, body)
	}
	code, _, body = doReq(t, "POST", testEnv.httpBase+"/api/v1/form", []byte("user=alice&tag=a&tag=b"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if code != 200 || !strings.Contains(string(body), "alice") {
		t.Fatalf("form 失败: %d %s", code, body)
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw1, _ := w.CreateFormFile("file1", "a.txt")
	fw1.Write([]byte("hello range"))
	fw2, _ := w.CreateFormFile("file2", "b.bin")
	fw2.Write([]byte{0, 1, 2, 3, 255})
	w.Close()
	code, _, body = doReq(t, "POST", testEnv.httpBase+"/api/v1/upload", buf.Bytes(), map[string]string{"Content-Type": w.FormDataContentType()})
	m := decodeJSON(t, body)
	if code != 200 || m["ok"] != true {
		t.Fatalf("upload 失败: %d %s", code, body)
	}
	code, hdr, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/download?type=png&size=32", nil, nil)
	if code != 200 || !strings.Contains(hdr.Get("Content-Type"), "image/png") || hdr.Get("Content-Disposition") == "" {
		t.Fatalf("download png 头不对: %d %v", code, hdr)
	}
	if !bytes.Equal(body[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		t.Fatal("download png 不是合法 PNG 头")
	}
}

func TestStatusRedirectCookieAuthETag(t *testing.T) {
	code, _, _ := doReq(t, "GET", testEnv.httpBase+"/api/v1/status/418", nil, nil)
	if code != 418 {
		t.Fatalf("status/418 实得 %d", code)
	}
	code, hdr, _ := doReq(t, "GET", testEnv.httpBase+"/api/v1/redirect?n=1&to=/api/v1/health", nil, nil)
	if code != 200 || hdr == nil {
		t.Fatalf("redirect 跟随失败 %d", code)
	}
	noFollow := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", testEnv.httpBase+"/api/v1/redirect?n=2&to=https://evil.example/x", nil)
	resp, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); strings.Contains(loc, "evil.example") {
		t.Fatalf("存在开放重定向漏洞: %s", loc)
	}

	code, hdr, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/cookies/set?name=tok&value=abc123", nil, nil)
	if code != 200 || hdr.Get("Set-Cookie") == "" {
		t.Fatalf("cookies/set 失败 %d", code)
	}
	_, _, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/cookies", nil, map[string]string{"Cookie": "tok=abc123"})
	if !strings.Contains(string(body), "abc123") {
		t.Fatalf("cookies 回显失败: %s", body)
	}

	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/auth/basic", nil, map[string]string{"Authorization": "Basic YWRtaW46cmFuZ2UxMjM="})
	if code != 200 {
		t.Fatalf("basic 正确凭据应 200，实得 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/auth/basic", nil, nil)
	if code != 401 {
		t.Fatalf("basic 无凭据应 401，实得 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/auth/bearer", nil, map[string]string{"Authorization": "Bearer test-range-token"})
	if code != 200 {
		t.Fatalf("bearer 失败 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/auth/apikey", nil, map[string]string{"X-API-Key": "range-key-123"})
	if code != 200 {
		t.Fatalf("apikey 失败 %d", code)
	}
	code, hdr, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/etag", nil, nil)
	if code != 200 || hdr.Get("ETag") == "" {
		t.Fatalf("etag 失败 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/etag", nil, map[string]string{"If-None-Match": hdr.Get("ETag")})
	if code != 304 {
		t.Fatalf("If-None-Match 应返回 304，实得 %d", code)
	}
}

func TestGzipDeflateChunkedSlowLarge(t *testing.T) {
	code, _, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/gzip?size=16", nil, nil)
	if code != 200 || len(body) < 100 {
		t.Fatalf("gzip 失败 %d len=%d", code, len(body))
	}

	tr := &http.Transport{DisableCompression: true}
	cl := &http.Client{Transport: tr}
	resp, err := cl.Get(testEnv.httpBase + "/api/v1/deflate?size=16")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("deflate 请求失败 %v", err)
	}
	if strings.Contains(resp.Header.Get("Content-Encoding"), "deflate") {
		zr, err := zlib.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("deflate zlib 解压失败: %v", err)
		}
		dec, _ := io.ReadAll(zr)
		if len(dec) == 0 {
			t.Fatal("deflate 解压为空")
		}
	}
	resp.Body.Close()

	start := time.Now()
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/slow?ms=500", nil, nil)
	if code != 200 || time.Since(start) < 450*time.Millisecond {
		t.Fatalf("slow 延迟不足: %v", time.Since(start))
	}

	code, hdr, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/large?mb=1", nil, nil)
	if code != 200 || len(body) < 500*1024 || (hdr.Get("Content-Length") != "" && fmt.Sprint(len(body)) != hdr.Get("Content-Length")) {
		t.Fatalf("large 异常: code=%d len=%d", code, len(body))
	}
}

func TestAntiCaptureAndCORS(t *testing.T) {
	_, _, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/proxy-check", nil, nil)
	if decodeJSON(t, body)["proxy_hint"] != false {
		t.Fatalf("直连不应 proxy_hint=true: %s", body)
	}
	code, _, body := doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/proxy-check?block=1", nil, map[string]string{"Via": "1.1 dingdong-proxy"})
	if code != 403 {
		t.Fatalf("带 Via 且 block=1 应 403，实得 %d %s", code, body)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/ua-check", nil, map[string]string{"User-Agent": "Go-http-client/1.1"})
	if code != 403 {
		t.Fatalf("错误 UA 应 403，实得 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/ua-check", nil, map[string]string{"User-Agent": "DDRange/1.0"})
	if code != 200 {
		t.Fatalf("正确 UA 应 200，实得 %d", code)
	}

	token := "tok-42"
	sign := sha256Hex([]byte(token + "|dd-salt"))
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/header-sign", nil, map[string]string{"X-Range-Token": token, "X-Range-Sign": sign})
	if code != 200 {
		t.Fatalf("正确签名应 200，实得 %d", code)
	}
	code, _, _ = doReq(t, "GET", testEnv.httpBase+"/api/v1/anti/header-sign", nil, map[string]string{"X-Range-Token": token, "X-Range-Sign": "bad"})
	if code != 403 {
		t.Fatalf("错误签名应 403，实得 %d", code)
	}

	_, hdr, _ := doReq(t, "GET", testEnv.httpBase+"/api/v1/cors/restricted", nil, nil)
	if hdr.Get("Access-Control-Allow-Origin") != "https://allowed.example" {
		t.Fatalf("restricted CORS 头不对: %v", hdr)
	}
}

func TestTLSAndMTLS(t *testing.T) {
	// 默认系统根证书不信任自签靶场 CA
	if _, err := http.Get(testEnv.httpsBase + "/api/v1/health"); err == nil {
		t.Fatal("默认系统信任库不应信任靶场自签 CA")
	}
	pool := tlsPool(t)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost"}}
	cl := &http.Client{Transport: tr}
	resp, err := cl.Get(testEnv.httpsBase + "/api/v1/http2")
	if err != nil {
		t.Fatalf("信任 CA 后 HTTPS 失败: %v", err)
	}
	m := decodeJSON(t, readAll(t, resp.Body))
	resp.Body.Close()
	if m["ok"] != true {
		t.Fatalf("HTTPS http2 接口异常: %v", m)
	}

	// mTLS：无客户端证书必须失败
	if _, err := cl.Get(testEnv.mtlsBase + "/api/v1/anti/mtls-info"); err == nil {
		t.Fatal("mTLS 端口无客户端证书不应握手成功")
	}
	cert, err := tls.LoadX509KeyPair(testEnv.certDir+"/client.crt", testEnv.certDir+"/client.key")
	if err != nil {
		t.Fatal(err)
	}
	mtlsTr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, ServerName: "localhost"}}
	mtlsCl := &http.Client{Transport: mtlsTr}
	resp2, err := mtlsCl.Get(testEnv.mtlsBase + "/api/v1/anti/mtls-info")
	if err != nil {
		t.Fatalf("带客户端证书 mTLS 请求失败: %v", err)
	}
	m2 := decodeJSON(t, readAll(t, resp2.Body))
	resp2.Body.Close()
	if m2["mtls"] != true || m2["client_cn"] != "dd-range-client" {
		t.Fatalf("mTLS 信息不符: %v", m2)
	}
	fmt.Println("TLS 与 mTLS 验证通过")
}

func readAll(t *testing.T, r io.Reader) []byte {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
