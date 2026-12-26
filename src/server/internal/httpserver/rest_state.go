package httpserver

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	code, err := strconv.Atoi(r.PathValue("code"))
	if err != nil || code < 100 || code > 599 {
		writeErr(w, http.StatusBadRequest, "INVALID_STATUS", "状态码必须是 100-599 的整数")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if code == http.StatusNoContent || code == http.StatusNotModified {
		w.WriteHeader(code)
		return
	}
	w.WriteHeader(code)
	if code >= 100 && code < 200 {
		return
	}
	_, _ = fmt.Fprintf(w, `{"ok":%t,"status":%d}`+"\n", code < 400, code)
}

func (a *App) handleRedirect(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	n := queryInt(r, "n", 1, 1, 10)
	to := q.Get("to")
	if to == "" {
		to = "/api/v1/health"
	}
	if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") {
		writeErr(w, http.StatusBadRequest, "INVALID_REDIRECT", "to 仅允许以单个 / 开头的相对路径")
		return
	}
	next := to
	if n > 1 {
		next = "/api/v1/redirect?n=" + strconv.Itoa(n-1) + "&to=" + url.QueryEscape(to)
	}
	w.Header().Set("Location", next)
	w.WriteHeader(http.StatusFound)
}

func (a *App) handleCookieSet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := q.Get("name")
	if name == "" {
		name = "dd_session"
	}
	value := q.Get("value")
	if value == "" {
		value = fmt.Sprintf("ts-%d", time.Now().UnixNano())
	}
	c := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
	}
	maxAge := 0
	if ma := q.Get("max_age"); ma != "" {
		if v, err := strconv.Atoi(ma); err == nil {
			maxAge = v
			c.MaxAge = v
		}
	}
	http.SetCookie(w, c)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"name":      name,
		"value":     value,
		"max_age":   maxAge,
		"path":      "/",
		"same_site": "Lax",
	})
}

func (a *App) handleCookies(w http.ResponseWriter, r *http.Request) {
	cookies := map[string]string{}
	for _, c := range r.Cookies() {
		cookies[c.Name] = c.Value
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cookies": cookies})
}

func (a *App) handleAuthBasic(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || subtle.ConstantTimeCompare([]byte(user), []byte("admin")) != 1 ||
		subtle.ConstantTimeCompare([]byte(pass), []byte("range123")) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="dd-range"`)
		writeErr(w, http.StatusUnauthorized, "AUTH_REQUIRED", "需要 Basic 认证 admin/range123")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": "admin", "scheme": "basic"})
}

func (a *App) handleAuthBearer(w http.ResponseWriter, r *http.Request) {
	const want = "Bearer test-range-token"
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="dd-range"`)
		writeErr(w, http.StatusUnauthorized, "AUTH_REQUIRED", "需要 Authorization: Bearer test-range-token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scheme": "bearer"})
}

func (a *App) handleAuthAPIKey(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-API-Key")
	if key == "" {
		key = r.URL.Query().Get("api_key")
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte("range-key-123")) != 1 {
		writeErr(w, http.StatusUnauthorized, "AUTH_REQUIRED", "需要 X-API-Key: range-key-123 或 query api_key")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scheme": "apikey"})
}

func (a *App) handleETag(w http.ResponseWriter, r *http.Request) {
	const etag = `"dd-range-v1"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	inm := r.Header.Get("If-None-Match")
	if inm != "" {
		for _, part := range strings.Split(inm, ",") {
			p := strings.TrimSpace(part)
			if p == etag || p == "*" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "etag": etag, "data": "叮咚 ETag 缓存测试载荷"})
}
