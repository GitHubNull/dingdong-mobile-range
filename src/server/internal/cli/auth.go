package cli

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net"
	"net/http"
	"strings"
)

const (
	// TokenBytes is the entropy of a generated token (32 bytes -> 43 base64url chars).
	TokenBytes = 32
)

// GenerateToken returns a 32-byte random token encoded as base64url without padding.
func GenerateToken() (string, error) {
	buf := make([]byte, TokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// NormalizeToken trims surrounding whitespace.
func NormalizeToken(token string) string {
	return strings.TrimSpace(token)
}

// ValidToken reports whether a token is long enough after trimming whitespace.
func ValidToken(token string) bool {
	return len(NormalizeToken(token)) >= MinTokenLength
}

// IsLoopbackAddr reports whether remoteAddr's host part is a loopback IP.
func IsLoopbackAddr(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else {
		host = strings.Trim(host, "[]")
	}
	if host == "" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// RemoteSource returns "local" for loopback peers, otherwise the peer IP.
func RemoteSource(remoteAddr string) string {
	if IsLoopbackAddr(remoteAddr) {
		return "local"
	}
	if h, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr)); err == nil && h != "" {
		return h
	}
	return strings.TrimSpace(remoteAddr)
}

// AccessDecision is the result of the /cli/v1/* access policy check.
type AccessDecision struct {
	Allowed  bool
	Status   int
	Code     string
	Message  string
	Source   string
	Loopback bool
}

// CheckAccess enforces enabled, Origin, loopback and remote Bearer token policies.
func CheckAccess(cfg Config, r *http.Request) AccessDecision {
	source := RemoteSource(r.RemoteAddr)
	if !cfg.Enabled {
		return AccessDecision{
			Status:  http.StatusForbidden,
			Code:    "cli_disabled",
			Message: "CLI 控制面未启用（生产默认关闭；可用 -cli on 或 DINGDONG_CLI=1 显式开启）",
			Source:  source,
		}
	}
	if r.Header.Get("Origin") != "" {
		return AccessDecision{
			Status:  http.StatusForbidden,
			Code:    "origin_forbidden",
			Message: "禁止带 Origin 头的跨源请求访问 CLI 控制面",
			Source:  source,
		}
	}
	if IsLoopbackAddr(r.RemoteAddr) {
		return AccessDecision{Allowed: true, Status: http.StatusOK, Source: "local", Loopback: true}
	}
	if !cfg.RemoteEnabled || !ValidToken(cfg.RemoteToken) {
		return AccessDecision{
			Status:  http.StatusForbidden,
			Code:    "forbidden",
			Message: "远程访问未启用或未配置有效 token",
			Source:  source,
		}
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if auth == "" {
		return AccessDecision{
			Status:  http.StatusUnauthorized,
			Code:    "unauthorized",
			Message: "远程访问需要 Authorization: Bearer <token>",
			Source:  source,
		}
	}
	if !bearerMatches(auth, NormalizeToken(cfg.RemoteToken)) {
		return AccessDecision{
			Status:  http.StatusForbidden,
			Code:    "forbidden",
			Message: "远程访问 token 无效",
			Source:  source,
		}
	}
	return AccessDecision{Allowed: true, Status: http.StatusOK, Source: source}
}

func bearerMatches(header, token string) bool {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return false
	}
	provided := strings.TrimSpace(parts[1])
	return subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}
