package httpserver

import (
	"net/http"
	"strings"

	webfs "dingdong-mobile-range/server/web"
)

func (a *App) registerWebRoutes(m *http.ServeMux) {
	serveAsset := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			data, err := webfs.FS.ReadFile(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			etag := `"` + sha256Hex(data) + `"`
			w.Header().Set("ETag", etag)
			w.Header().Set("Cache-Control", "no-cache")
			if match := r.Header.Get("If-None-Match"); match != "" {
				for _, part := range strings.Split(match, ",") {
					p := strings.TrimSpace(part)
					if p == etag || p == "*" {
						w.WriteHeader(http.StatusNotModified)
						return
					}
				}
			}
			ct := "application/octet-stream"
			switch {
			case strings.HasSuffix(name, ".html"):
				ct = "text/html; charset=utf-8"
			case strings.HasSuffix(name, ".js"):
				ct = "application/javascript; charset=utf-8"
			case strings.HasSuffix(name, ".css"):
				ct = "text/css; charset=utf-8"
			}
			w.Header().Set("Content-Type", ct)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		}
	}
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		serveAsset("index.html")(w, r)
	})
	m.HandleFunc("GET /index.html", serveAsset("index.html"))
	m.HandleFunc("GET /assets/app.js", serveAsset("assets/app.js"))
	m.HandleFunc("GET /assets/style.css", serveAsset("assets/style.css"))
	m.HandleFunc("GET /h5", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	})
}
