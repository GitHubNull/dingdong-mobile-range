package httpserver

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dingdong-mobile-range/server/gen/rangev1"
	"dingdong-mobile-range/server/internal/grpcsrv"
	"github.com/gorilla/websocket"
	"golang.org/x/net/http2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func startRealServer(t *testing.T, handler http.Handler, tlsCfg *tls.Config) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: handler, TLSConfig: tlsCfg}
	if tlsCfg != nil {
		if err := http2.ConfigureServer(srv, &http2.Server{}); err != nil {
			t.Fatalf("configure http2: %v", err)
		}
		ln = tls.NewListener(ln, tlsCfg)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

func caPool(t *testing.T, certDir string) *x509.CertPool {
	t.Helper()
	pemBytes, err := os.ReadFile(filepath.Join(certDir, "ca.crt"))
	if err != nil {
		t.Fatalf("read ca.crt: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pemBytes)
	return pool
}

func TestH2CPriorKnowledgeAndWS(t *testing.T) {
	addr := startRealServer(t, HTTPHandler(NewApp(false).Handler()), nil)
	// HTTP/2 prior-knowledge cleartext request
	tr := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, a string, _ *tls.Config) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, a)
		},
	}
	h2Client := &http.Client{Transport: tr}
	resp, err := h2Client.Get("http://" + addr + "/api/v1/http2")
	if err != nil {
		t.Fatalf("h2c prior-knowledge GET failed: %v", err)
	}
	m := decodeMap(t, getBody(t, resp))
	if resp.ProtoMajor != 2 || m["proto_major"] != float64(2) || m["tls"] != false {
		t.Fatalf("expected HTTP/2.0 cleartext, got proto=%v m=%v", resp.Proto, m)
	}
	// WebSocket upgrade through h2c handler must still get HTTP/1.1 101.
	ws, respWS, err := websocket.DefaultDialer.Dial("ws://"+addr+"/ws/echo", nil)
	if err != nil {
		t.Fatalf("ws dial via h2c handler failed: %v", err)
	}
	if respWS.StatusCode != 101 {
		t.Fatalf("expected 101 switching protocols, got %d", respWS.StatusCode)
	}
	defer ws.Close()
	if err := ws.WriteMessage(websocket.TextMessage, []byte("ping-echo-测试")); err != nil {
		t.Fatal(err)
	}
	mt, msg, err := ws.ReadMessage()
	if err != nil || mt != websocket.TextMessage || string(msg) != "ping-echo-测试" {
		t.Fatalf("ws text echo mismatch mt=%d msg=%q err=%v", mt, msg, err)
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte{1, 2, 255}); err != nil {
		t.Fatal(err)
	}
	mt2, bin, err := ws.ReadMessage()
	if err != nil || mt2 != websocket.BinaryMessage || string(bin) != string([]byte{1, 2, 255}) {
		t.Fatalf("ws binary echo mismatch %v %v", bin, err)
	}
	// info query
	_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"op":"info"}`))
	_, infoMsg, _ := ws.ReadMessage()
	if !strings.Contains(string(infoMsg), "remote_addr") {
		t.Fatalf("ws info unexpected: %s", infoMsg)
	}
}

func TestWSSubprotocolAndHeartbeat(t *testing.T) {
	addr := startRealServer(t, HTTPHandler(NewApp(false).Handler()), nil)
	d := websocket.Dialer{Subprotocols: []string{"dd.proto.v2", "dd.proto.v1"}}
	conn, _, err := d.Dial("ws://"+addr+"/ws/subprotocol", nil)
	if err != nil {
		t.Fatalf("subprotocol dial failed: %v", err)
	}
	defer conn.Close()
	if conn.Subprotocol() != "dd.proto.v1" && conn.Subprotocol() != "dd.proto.v2" {
		t.Fatalf("expected negotiated subprotocol, got %q", conn.Subprotocol())
	}
	_, msg, err := conn.ReadMessage()
	if err != nil || !strings.Contains(string(msg), `"selected_subprotocol":"`+conn.Subprotocol()+`"`) {
		t.Fatalf("subprotocol first frame: %s err=%v", msg, err)
	}
	// Without client subprotocol header: connects normally.
	c2, _, err := websocket.DefaultDialer.Dial("ws://"+addr+"/ws/subprotocol", nil)
	if err != nil {
		t.Fatalf("no-subprotocol dial failed: %v", err)
	}
	c2.Close()

	// Heartbeat: client must respond to pings (gorilla default ping handler sends pong).
	hb, _, err := websocket.DefaultDialer.Dial("ws://"+addr+"/ws/heartbeat?interval_ms=80", nil)
	if err != nil {
		t.Fatalf("heartbeat dial failed: %v", err)
	}
	defer hb.Close()
	_ = hb.SetReadDeadline(time.Now().Add(3 * time.Second))
	foundRTT := false
	for i := 0; i < 20; i++ {
		_, hm, err := hb.ReadMessage()
		if err != nil {
			break
		}
		if strings.Contains(string(hm), "pong_rtt") {
			foundRTT = true
			break
		}
	}
	if !foundRTT {
		t.Fatalf("did not receive pong_rtt from heartbeat endpoint")
	}
}

func TestHTTPSGRPCAndWSS(t *testing.T) {
	certDir := ResolveCertDir("")
	tlsCfg, err := LoadTLSConfig(certDir, false)
	if err != nil {
		t.Fatalf("LoadTLSConfig: %v", err)
	}
	gs := grpcsrv.NewServer()
	defer gs.Stop()
	addr := startRealServer(t, WrapGRPC(NewApp(false).Handler(), gs), tlsCfg)
	pool := caPool(t, certDir)

	// HTTPS REST via HTTP/2 ALPN
	tr := &http2.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost"}}
	client := &http.Client{Transport: tr}
	resp, err := client.Get("https://" + addr + "/api/v1/http2")
	if err != nil {
		t.Fatalf("https http2 request failed: %v", err)
	}
	m := decodeMap(t, getBody(t, resp))
	if m["proto_major"] != float64(2) || m["tls"] != true {
		t.Fatalf("expected TLS HTTP/2, got %v", m)
	}

	// gRPC four RPCs + health
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs: pool, ServerName: "localhost",
	})))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rc := rangev1.NewRangeClient(conn)
	echo, err := rc.Echo(ctx, &rangev1.EchoRequest{Message: "hi-grpc", Metadata: map[string]string{"k1": "v1"}})
	if err != nil {
		t.Fatalf("gRPC Echo failed: %v", err)
	}
	if echo.Message != "hi-grpc" || echo.Metadata["k1"] != "v1" || echo.Metadata["server"] != "dingdong-mobile-range" || echo.Peer == "" {
		t.Fatalf("unexpected echo reply: %v", echo)
	}

	ss, err := rc.ServerStream(ctx, &rangev1.StreamRequest{Count: 3, IntervalMs: 10, Prefix: "p"})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for {
		chunk, err := ss.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		count++
		want := fmt.Sprintf("p#%d", chunk.Seq)
		if chunk.Payload != want {
			t.Fatalf("server stream payload mismatch: %s want %s", chunk.Payload, want)
		}
	}
	if count != 3 {
		t.Fatalf("expected 3 stream chunks, got %d", count)
	}

	cs, err := rc.ClientStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := cs.Send(&rangev1.StreamChunk{Seq: int32(i), Payload: "abcd"}); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := cs.CloseAndRecv()
	if err != nil || sum.Received != 4 || sum.TotalBytes != 16 {
		t.Fatalf("client stream summary mismatch: %v err=%v", sum, err)
	}

	bs, err := rc.BidiStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_ = bs.Send(&rangev1.StreamChunk{Seq: 7, Payload: "bidi-hello"})
	gotBidi, err := bs.Recv()
	if err != nil || gotBidi.Seq != 7 || gotBidi.Payload != "bidi-hello" {
		t.Fatalf("bidi echo mismatch: %v err=%v", gotBidi, err)
	}

	hResp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || hResp.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("health check failed: %v err=%v", hResp, err)
	}

	// WSS over HTTPS
	wssDialer := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost"}}
	ws, _, err := wssDialer.Dial("wss://"+addr+"/ws/echo", nil)
	if err != nil {
		t.Fatalf("wss dial failed: %v", err)
	}
	_ = ws.WriteMessage(websocket.TextMessage, []byte("over-wss"))
	_, wm, err := ws.ReadMessage()
	ws.Close()
	if err != nil || string(wm) != "over-wss" {
		t.Fatalf("wss echo failed: %s %v", wm, err)
	}
}

func TestMTLSListener(t *testing.T) {
	certDir := ResolveCertDir("")
	tlsCfg, err := LoadTLSConfig(certDir, true)
	if err != nil {
		t.Fatalf("LoadTLSConfig mTLS: %v", err)
	}
	addr := startRealServer(t, WrapGRPC(NewApp(true).Handler(), grpcsrv.NewServer()), tlsCfg)
	pool := caPool(t, certDir)

	// With client certificate -> 200 mtls:true
	cliCert, err := tls.LoadX509KeyPair(filepath.Join(certDir, "client.crt"), filepath.Join(certDir, "client.key"))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: pool, ServerName: "localhost", Certificates: []tls.Certificate{cliCert},
	}}}
	resp, err := client.Get("https://" + addr + "/api/v1/anti/mtls-info")
	if err != nil {
		t.Fatalf("mTLS client with cert failed: %v", err)
	}
	m := decodeMap(t, getBody(t, resp))
	if resp.StatusCode != 200 || m["mtls"] != true || m["client_cn"] != "dd-range-client" {
		t.Fatalf("unexpected mTLS info: %v", m)
	}

	// Without client certificate -> must fail.
	noCertClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: pool, ServerName: "localhost",
	}}}
	r2, err := noCertClient.Get("https://" + addr + "/api/v1/anti/mtls-info")
	if err == nil {
		r2.Body.Close()
		t.Fatalf("expected TLS failure without client cert, got status %d", r2.StatusCode)
	}
}

func TestH5PagesAndCaching(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	r, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body := getBody(t, r)
	if r.StatusCode != 200 || !strings.Contains(body, "叮咚移动端靶场 H5") {
		t.Fatalf("index page invalid: %d", r.StatusCode)
	}
	js, _ := http.Get(srv.URL + "/assets/app.js")
	jsETag := js.Header.Get("ETag")
	jsBody := getBody(t, js)
	if js.Header.Get("Content-Type") != "application/javascript; charset=utf-8" || !strings.Contains(jsBody, "header-sign") {
		t.Fatalf("app.js invalid")
	}
	req304, _ := http.NewRequest("GET", srv.URL+"/assets/app.js", nil)
	req304.Header.Set("If-None-Match", jsETag)
	r304, _ := http.DefaultClient.Do(req304)
	r304.Body.Close()
	if r304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", r304.StatusCode)
	}
	noRedir := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	h5, _ := noRedir.Get(srv.URL + "/h5")
	h5.Body.Close()
	if h5.StatusCode != 302 || h5.Header.Get("Location") != "/" {
		t.Fatalf("/h5 redirect failed: %d %s", h5.StatusCode, h5.Header.Get("Location"))
	}
}
