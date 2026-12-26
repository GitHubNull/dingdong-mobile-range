package range_test

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type envInfo struct {
	host      string
	httpPort  int
	httpsPort int
	mtlsPort  int
	certDir   string
	httpBase  string
	httpsBase string
	mtlsBase  string
}

var testEnv envInfo

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func repoRoot() string {
	wd, _ := os.Getwd()
	return filepath.Dir(wd)
}

func TestMain(m *testing.M) {
	bin := os.Getenv("RANGE_SERVER_BIN")
	if bin == "" {
		bin = filepath.Join(repoRoot(), "tmp", "range-server-test")
	}
	if _, err := os.Stat(bin); err != nil {
		fmt.Fprintf(os.Stderr, "服务端测试二进制不存在：%s（请先构建）\n", bin)
		os.Exit(1)
	}
	certDir := filepath.Join(repoRoot(), "src", "shared", "certs")
	testEnv = envInfo{
		host:      "127.0.0.1",
		httpPort:  freePort(),
		httpsPort: freePort(),
		mtlsPort:  freePort(),
		certDir:   certDir,
	}
	testEnv.httpBase = fmt.Sprintf("http://%s:%d", testEnv.host, testEnv.httpPort)
	testEnv.httpsBase = fmt.Sprintf("https://%s:%d", testEnv.host, testEnv.httpsPort)
	testEnv.mtlsBase = fmt.Sprintf("https://%s:%d", testEnv.host, testEnv.mtlsPort)

	cmd := exec.Command(bin,
		"-host", testEnv.host,
		"-http-port", fmt.Sprint(testEnv.httpPort),
		"-https-port", fmt.Sprint(testEnv.httpsPort),
		"-mtls-port", fmt.Sprint(testEnv.mtlsPort),
		"-cert-dir", certDir,
	)
	logFile, err := os.Create(filepath.Join(repoRoot(), "tmp", "range-server-test.log"))
	if err == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动服务端失败：%v\n", err)
		os.Exit(1)
	}
	ready := false
	for i := 0; i < 100; i++ {
		resp, err := http.Get(testEnv.httpBase + "/api/v1/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				ready = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	code := 1
	if ready {
		code = m.Run()
	} else {
		fmt.Fprintln(os.Stderr, "服务端就绪超时")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if logFile != nil {
		logFile.Close()
	}
	os.Exit(code)
}

func tlsPool(t *testing.T) *x509.CertPool {
	t.Helper()
	pool := x509.NewCertPool()
	pemBytes, err := os.ReadFile(filepath.Join(testEnv.certDir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if !pool.AppendCertsFromPEM(pemBytes) {
		t.Fatal("追加 CA 失败")
	}
	return pool
}

func doReq(t *testing.T, method, url string, body []byte, hdr map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败 %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取响应失败: %v", err)
	}
	return resp.StatusCode, resp.Header, data
}

func decodeJSON(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("JSON 解析失败: %v, body=%.300s", err, string(b))
	}
	return m
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
