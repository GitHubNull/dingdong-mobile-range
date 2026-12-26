package httpserver

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"dingdong-mobile-range/server/internal/cli"
)

func newCLIServer(cfg cli.Config, records *cli.RecordRing) *cli.Server {
	return cli.NewServer(cfg, cli.ServerOptions{
		Name:    serviceName,
		Version: serviceVersion,
		Profile: cfg.Profile,
		Records: records,
		Commands: map[string]cli.CommandFunc{
			"health": func(map[string]any) (any, *cli.CommandError) {
				return healthPayload(), nil
			},
			"scenarios": func(map[string]any) (any, *cli.CommandError) {
				return map[string]any{"ok": true, "scenarios": scenarioCatalog()}, nil
			},
		},
		Catalog: []cli.Capability{
			{Name: "health", Category: "core", Summary: "健康检查（同 /api/v1/health）", ArgsExample: "{}"},
			{Name: "scenarios", Category: "core", Summary: "端点/场景目录（回显/上传/SSE/HTTP2/反抓包等）", ArgsExample: "{}"},
		},
	})
}

func (a *App) recordsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.records == nil || strings.HasPrefix(r.URL.Path, "/cli/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		a.records.Add(cli.Record{
			Method:     r.Method,
			Path:       r.URL.Path,
			Status:     status,
			DurationMs: time.Since(start).Milliseconds(),
			Timestamp:  start.UTC().Format(time.RFC3339Nano),
		})
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(data []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(data)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("底层 ResponseWriter 不支持 Hijack")
	}
	if s.status == 0 {
		s.status = http.StatusSwitchingProtocols
	}
	return h.Hijack()
}

func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
