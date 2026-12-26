package range_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	rangev1 "dingdong-mobile-range/server/gen/rangev1"
	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestWSEchoBinaryAndSubprotocol(t *testing.T) {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	c, resp, err := dialer.Dial("ws://"+testEnv.host+fmt.Sprintf(":%d", testEnv.httpPort)+"/ws/echo", nil)
	if err != nil {
		t.Fatalf("WS echo 连接失败: %v (resp=%v)", err, resp)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := c.WriteMessage(websocket.TextMessage, []byte("你好 ws")); err != nil {
		t.Fatal(err)
	}
	mt, msg, err := c.ReadMessage()
	if err != nil || mt != websocket.TextMessage || string(msg) != "你好 ws" {
		t.Fatalf("WS 文本回显异常: mt=%d msg=%s err=%v", mt, msg, err)
	}
	bin := []byte{0x00, 0xff, 0x01, 0x02}
	if err := c.WriteMessage(websocket.BinaryMessage, bin); err != nil {
		t.Fatal(err)
	}
	mt, got, err := c.ReadMessage()
	if err != nil || mt != websocket.BinaryMessage || string(got) != string(bin) {
		t.Fatalf("WS 二进制回显异常: mt=%d err=%v", mt, err)
	}

	hdr := http.Header{"Sec-WebSocket-Protocol": []string{"dd.proto.v2", "dd.proto.v1"}}
	c2, _, err := dialer.Dial("ws://"+testEnv.host+fmt.Sprintf(":%d", testEnv.httpPort)+"/ws/subprotocol", hdr)
	if err != nil {
		t.Fatalf("WS 子协议连接失败: %v", err)
	}
	defer c2.Close()
	if sub := c2.Subprotocol(); sub != "dd.proto.v1" && sub != "dd.proto.v2" {
		t.Fatalf("子协议协商结果异常: %s", sub)
	}
	c2.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg2, err := c2.ReadMessage()
	if err != nil || !strings.Contains(string(msg2), "dd.proto.v") {
		t.Fatalf("子协议首帧异常: %s err=%v", msg2, err)
	}

	// WSS（HTTPS 端口上的 WebSocket）
	tlsDialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		TLSClientConfig:  &tls.Config{RootCAs: tlsPool(t), ServerName: "localhost"},
	}
	u, _ := url.Parse(testEnv.httpsBase)
	wssURL := fmt.Sprintf("wss://%s/ws/echo", u.Host)
	c3, _, err := tlsDialer.Dial(wssURL, nil)
	if err != nil {
		t.Fatalf("WSS 连接失败: %v", err)
	}
	defer c3.Close()
	c3.WriteMessage(websocket.TextMessage, []byte("secure"))
	c3.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, m3, err := c3.ReadMessage()
	if err != nil || string(m3) != "secure" {
		t.Fatalf("WSS 回显失败: %s %v", m3, err)
	}
}

func TestSSEStream(t *testing.T) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(testEnv.httpBase + "/api/v1/sse?count=3&interval_ms=30")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("SSE 请求失败: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type 异常: %s", ct)
	}
	data := string(readAll(t, resp.Body))
	if strings.Count(data, "data:") != 3 {
		t.Fatalf("SSE 应收到 3 条 data，实收:\n%s", data)
	}
}

func TestGRPCAllRPCs(t *testing.T) {
	creds := credentials.NewTLS(&tls.Config{RootCAs: tlsPool(t), ServerName: "localhost"})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, fmt.Sprintf("127.0.0.1:%d", testEnv.httpsPort), grpc.WithTransportCredentials(creds), grpc.WithBlock())
	if err != nil {
		t.Fatalf("gRPC 连接失败: %v", err)
	}
	defer conn.Close()

	hc := healthpb.NewHealthClient(conn)
	hresp, err := hc.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || hresp.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("gRPC health 检查失败: %v %v", hresp, err)
	}

	cli := rangev1.NewRangeClient(conn)
	er, err := cli.Echo(ctx, &rangev1.EchoRequest{Message: "grpc 叮咚"})
	if err != nil || er.Message != "grpc 叮咚" {
		t.Fatalf("gRPC Echo 失败: %v %v", er, err)
	}

	ss, err := cli.ServerStream(ctx, &rangev1.StreamRequest{Count: 3, IntervalMs: 20, Prefix: "p"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		_, err := ss.Recv()
		if err != nil {
			break
		}
		count++
	}
	if count != 3 {
		t.Fatalf("ServerStream 应收 3 条，实收 %d", count)
	}

	cs, err := cli.ClientStream(ctx)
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
		t.Fatalf("ClientStream 汇总异常: %v %v", sum, err)
	}

	bs, err := cli.BidiStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := bs.Send(&rangev1.StreamChunk{Seq: 7, Payload: "ping-bidi"}); err != nil {
		t.Fatal(err)
	}
	bmsg, err := bs.Recv()
	if err != nil || bmsg.Payload != "ping-bidi" {
		t.Fatalf("BidiStream 首条异常: %v %v", bmsg, err)
	}
	bs.CloseSend()
}
