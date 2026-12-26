package httpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

func (a *App) handleProxyCheck(w http.ResponseWriter, r *http.Request) {
	signals := []string{}
	proxyHeaders := []string{
		"Via", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
		"Forwarded", "Proxy-Connection", "Proxy-Authorization", "X-ProxyUser-Ip",
		"X-Original-Forwarded-For",
	}
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			signals = append(signals, h)
		}
	}
	if strings.HasPrefix(r.RequestURI, "http://") || strings.HasPrefix(r.RequestURI, "https://") {
		signals = append(signals, "absolute_form_request_uri")
	}
	proxyHint := len(signals) > 0
	tlsProto := "http/1.1"
	if r.ProtoMajor == 2 {
		tlsProto = "h2"
	}
	if r.URL.Query().Get("block") == "1" && proxyHint {
		writeErrExtra(w, http.StatusForbidden, "PROXY_DETECTED", "检测到代理转发特征头", map[string]any{
			"signals": signals,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"proxy_hint":  proxyHint,
		"signals":     signals,
		"remote_addr": r.RemoteAddr,
		"tls_proto":   tlsProto,
	})
}

func (a *App) handleUACheck(w http.ResponseWriter, r *http.Request) {
	ua := r.Header.Get("User-Agent")
	if !strings.Contains(ua, "DDRange/") {
		writeErr(w, http.StatusForbidden, "UA_BLOCKED", "User-Agent 必须包含 DDRange/（例如 DDRange/1.0）")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user_agent": ua, "matched": true})
}

func expectedSign(token string) string {
	sum := sha256.Sum256([]byte(token + "|dd-salt"))
	return hex.EncodeToString(sum[:])
}

func (a *App) handleHeaderSign(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Range-Token")
	got := strings.TrimSpace(r.Header.Get("X-Range-Sign"))
	want := expectedSign(token)
	if token == "" || !strings.EqualFold(got, want) {
		writeErrExtra(w, http.StatusForbidden, "SIGN_MISMATCH", "签名不匹配：要求 X-Range-Sign = hex(sha256(token + \"|dd-salt\"))，token 见请求头 X-Range-Token", map[string]any{
			"verified":      false,
			"expected_sign": want,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verified": true})
}

func (a *App) handleMTLSInfo(w http.ResponseWriter, r *http.Request) {
	if !a.isMTLS {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mtls": false})
		return
	}
	cn := ""
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		cn = r.TLS.PeerCertificates[0].Subject.CommonName
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mtls": true, "client_cn": cn})
}
