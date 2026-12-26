package httpserver

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
)

const (
	serviceName    = "dingdong-mobile-range"
	serviceVersion = "0.1.0"
	maxEchoBody    = 32 << 20
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeErrExtra(w, status, code, msg, nil)
}

func writeErrExtra(w http.ResponseWriter, status int, code, msg string, extra map[string]any) {
	errObj := map[string]any{"code": code, "message": msg}
	for k, v := range extra {
		errObj[k] = v
	}
	writeJSON(w, status, map[string]any{"ok": false, "error": errObj})
}

func queryInt(r *http.Request, key string, def, minVal, maxVal int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	if n < minVal {
		return minVal
	}
	if n > maxVal {
		return maxVal
	}
	return n
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func tlsInfo(r *http.Request) map[string]any {
	if r.TLS == nil {
		return map[string]any{
			"enabled": false,
			"version": "",
			"proto":   r.Proto,
			"sni":     "",
		}
	}
	proto := "http/1.1"
	if r.ProtoMajor == 2 {
		proto = "h2"
	}
	return map[string]any{
		"enabled": true,
		"version": tlsVersionName(r.TLS.Version),
		"proto":   proto,
		"sni":     r.TLS.ServerName,
	}
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "TLS1.3"
	case tls.VersionTLS12:
		return "TLS1.2"
	case tls.VersionTLS11:
		return "TLS1.1"
	case tls.VersionTLS10:
		return "TLS1.0"
	default:
		return "unknown"
	}
}
