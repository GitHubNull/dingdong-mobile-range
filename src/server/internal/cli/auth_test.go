package cli

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenerateToken(t *testing.T) {
	tok, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 43 {
		t.Fatalf("token length = %d, want 43", len(tok))
	}
	if strings.ContainsAny(tok, "+/=") {
		t.Fatalf("token should be unpadded base64url: %q", tok)
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != TokenBytes {
		t.Fatalf("decode token: len=%d err=%v", len(raw), err)
	}
	tok2, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	if tok == tok2 {
		t.Fatal("two generated tokens should differ")
	}
	if !ValidToken(tok) {
		t.Fatal("generated token should be valid")
	}
	if ValidToken("  1234567890abcd  ") {
		t.Fatal("15-char trimmed token should be invalid")
	}
	if !ValidToken(" 1234567890abcdef ") {
		t.Fatal("16-char trimmed token should be valid")
	}
}

func TestIsLoopbackAddr(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:18081", true},
		{"127.0.0.2:1", true},
		{"[::1]:443", true},
		{"::1", true},
		{"127.0.0.1", true},
		{"10.0.2.2:18081", false},
		{"192.168.1.10:1234", false},
		{"192.0.2.1:1234", false},
		{"0.0.0.0:18081", false},
		{"[::ffff:127.0.0.1]:80", true},
		{"[2001:db8::1]:80", false},
		{"", false},
		{"not-an-ip:80", false},
	}
	for _, tc := range cases {
		if got := IsLoopbackAddr(tc.addr); got != tc.want {
			t.Errorf("IsLoopbackAddr(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestRemoteSource(t *testing.T) {
	if got := RemoteSource("127.0.0.1:1234"); got != "local" {
		t.Fatalf("loopback source = %q", got)
	}
	if got := RemoteSource("10.0.2.2:1234"); got != "10.0.2.2" {
		t.Fatalf("remote source = %q", got)
	}
}

func TestCheckAccessMatrix(t *testing.T) {
	const token = "0123456789abcdef"
	enabledRemote := Config{Enabled: true, RemoteEnabled: true, RemoteToken: token, Profile: "dev"}
	disabled := Config{Enabled: false, Profile: "dev"}
	remoteOff := Config{Enabled: true, RemoteEnabled: false, Profile: "dev"}

	type testCase struct {
		name       string
		cfg        Config
		remoteAddr string
		headers    map[string]string
		wantAllow  bool
		wantStatus int
		wantCode   string
		wantSource string
	}
	cases := []testCase{
		{
			name:       "loopback allowed without token",
			cfg:        enabledRemote,
			remoteAddr: "127.0.0.1:5000",
			wantAllow:  true,
			wantStatus: 200,
			wantSource: "local",
		},
		{
			name:       "loopback ipv6 allowed",
			cfg:        enabledRemote,
			remoteAddr: "[::1]:5000",
			wantAllow:  true,
			wantStatus: 200,
			wantSource: "local",
		},
		{
			name:       "loopback ignores x-forwarded-for spoof",
			cfg:        enabledRemote,
			remoteAddr: "127.0.0.1:5000",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.9"},
			wantAllow:  true,
			wantStatus: 200,
			wantSource: "local",
		},
		{
			name:       "disabled forbidden",
			cfg:        disabled,
			remoteAddr: "127.0.0.1:5000",
			wantStatus: 403,
			wantCode:   "cli_disabled",
			wantSource: "local",
		},
		{
			name:       "origin forbidden even loopback",
			cfg:        enabledRemote,
			remoteAddr: "127.0.0.1:5000",
			headers:    map[string]string{"Origin": "https://evil.example"},
			wantStatus: 403,
			wantCode:   "origin_forbidden",
			wantSource: "local",
		},
		{
			name:       "remote disabled denies non-loopback",
			cfg:        remoteOff,
			remoteAddr: "10.0.2.2:5000",
			wantStatus: 403,
			wantCode:   "forbidden",
			wantSource: "10.0.2.2",
		},
		{
			name:       "non-loopback missing auth returns 401",
			cfg:        enabledRemote,
			remoteAddr: "10.0.2.2:5000",
			wantStatus: 401,
			wantCode:   "unauthorized",
			wantSource: "10.0.2.2",
		},
		{
			name:       "non-loopback wrong token returns 403",
			cfg:        enabledRemote,
			remoteAddr: "10.0.2.2:5000",
			headers:    map[string]string{"Authorization": "Bearer wrong-token-1234567890"},
			wantStatus: 403,
			wantCode:   "forbidden",
			wantSource: "10.0.2.2",
		},
		{
			name:       "non-loopback bad scheme returns 403",
			cfg:        enabledRemote,
			remoteAddr: "10.0.2.2:5000",
			headers:    map[string]string{"Authorization": "Basic " + token},
			wantStatus: 403,
			wantCode:   "forbidden",
			wantSource: "10.0.2.2",
		},
		{
			name:       "non-loopback correct token allowed",
			cfg:        enabledRemote,
			remoteAddr: "192.168.1.20:5000",
			headers:    map[string]string{"Authorization": "Bearer " + token},
			wantAllow:  true,
			wantStatus: 200,
			wantSource: "192.168.1.20",
		},
		{
			name:       "non-loopback bearer scheme case insensitive",
			cfg:        enabledRemote,
			remoteAddr: "192.168.1.20:5000",
			headers:    map[string]string{"Authorization": "bearer " + token},
			wantAllow:  true,
			wantStatus: 200,
			wantSource: "192.168.1.20",
		},
		{
			name:       "non-loopback xff cannot spoof loopback",
			cfg:        enabledRemote,
			remoteAddr: "192.168.1.20:5000",
			headers:    map[string]string{"X-Forwarded-For": "127.0.0.1"},
			wantStatus: 401,
			wantCode:   "unauthorized",
			wantSource: "192.168.1.20",
		},
		{
			name:       "non-loopback with origin and valid token forbidden",
			cfg:        enabledRemote,
			remoteAddr: "192.168.1.20:5000",
			headers: map[string]string{
				"Authorization": "Bearer " + token,
				"Origin":        "http://localhost:3000",
			},
			wantStatus: 403,
			wantCode:   "origin_forbidden",
			wantSource: "192.168.1.20",
		},
		{
			name:       "remote enabled but token invalid config denies with 403",
			cfg:        Config{Enabled: true, RemoteEnabled: true, RemoteToken: "short", Profile: "dev"},
			remoteAddr: "192.168.1.20:5000",
			headers:    map[string]string{"Authorization": "Bearer short"},
			wantStatus: 403,
			wantCode:   "forbidden",
			wantSource: "192.168.1.20",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/cli/v1/status", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			got := CheckAccess(tc.cfg, req)
			if got.Allowed != tc.wantAllow || got.Status != tc.wantStatus {
				t.Fatalf("decision = %+v, want allow=%v status=%d", got, tc.wantAllow, tc.wantStatus)
			}
			if tc.wantCode != "" && got.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", got.Code, tc.wantCode)
			}
			if got.Source != tc.wantSource {
				t.Fatalf("source = %q, want %q", got.Source, tc.wantSource)
			}
		})
	}
}

func TestDisabledMessageExact(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/cli/v1/status", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	got := CheckAccess(Config{Enabled: false}, req)
	want := "CLI 控制面未启用（生产默认关闭；可用 -cli on 或 DINGDONG_CLI=1 显式开启）"
	if got.Message != want {
		t.Fatalf("disabled message = %q, want %q", got.Message, want)
	}
}
