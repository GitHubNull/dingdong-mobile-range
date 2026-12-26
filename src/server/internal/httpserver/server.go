// Package httpserver implements the REST, H5 static, CORS and TLS/gRPC multiplexing handlers.
package httpserver

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dingdong-mobile-range/server/internal/buildinfo"
	"dingdong-mobile-range/server/internal/cli"
	"dingdong-mobile-range/server/internal/wssrv"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/grpc"
)

// App holds per-listener handler state.
type App struct {
	isMTLS    bool
	mux       *http.ServeMux
	cliServer *cli.Server
	records   *cli.RecordRing
}

// AppOptions injects optional CLI control-plane config and shared record ring.
type AppOptions struct {
	CLIConfig *cli.Config
	Records   *cli.RecordRing
}

// NewApp builds a REST + WS + H5 handler. isMTLS marks the mutual-TLS listener.
func NewApp(isMTLS bool) *App {
	return NewAppWithOptions(isMTLS, AppOptions{})
}

// NewAppWithOptions builds an App with explicit CLI config / shared records.
func NewAppWithOptions(isMTLS bool, opts AppOptions) *App {
	cfg := cli.Config{
		Enabled:       !buildinfo.IsProd(),
		RemoteEnabled: false,
		Profile:       buildinfo.Profile(),
	}
	if opts.CLIConfig != nil {
		cfg = *opts.CLIConfig
		if cfg.Profile == "" {
			cfg.Profile = buildinfo.Profile()
		}
	}
	records := opts.Records
	if records == nil {
		records = cli.NewRecordRing(cli.DefaultRecordCapacity)
	}
	a := &App{isMTLS: isMTLS, mux: http.NewServeMux(), records: records}
	a.registerRoutes()
	a.cliServer = newCLIServer(cfg, records)
	return a
}

func (a *App) registerRoutes() {
	m := a.mux
	m.HandleFunc("GET /api/v1/health", a.handleHealth)
	m.HandleFunc("GET /api/v1/scenarios", a.handleScenarios)
	m.HandleFunc("/api/v1/echo", a.handleEcho)

	m.HandleFunc("GET /api/v1/json", a.handleJSON)
	m.HandleFunc("POST /api/v1/json/echo", a.handleJSONEcho)
	m.HandleFunc("GET /api/v1/form", a.handleFormPage)
	m.HandleFunc("POST /api/v1/form", a.handleFormSubmit)
	m.HandleFunc("POST /api/v1/upload", a.handleUpload)
	m.HandleFunc("GET /api/v1/download", a.handleDownload)

	m.HandleFunc("GET /api/v1/status/{code}", a.handleStatus)
	m.HandleFunc("GET /api/v1/redirect", a.handleRedirect)
	m.HandleFunc("GET /api/v1/cookies/set", a.handleCookieSet)
	m.HandleFunc("GET /api/v1/cookies", a.handleCookies)
	m.HandleFunc("GET /api/v1/auth/basic", a.handleAuthBasic)
	m.HandleFunc("GET /api/v1/auth/bearer", a.handleAuthBearer)
	m.HandleFunc("GET /api/v1/auth/apikey", a.handleAuthAPIKey)
	m.HandleFunc("GET /api/v1/etag", a.handleETag)

	m.HandleFunc("GET /api/v1/gzip", a.handleGzip)
	m.HandleFunc("GET /api/v1/deflate", a.handleDeflate)
	m.HandleFunc("GET /api/v1/chunked", a.handleChunked)
	m.HandleFunc("GET /api/v1/large", a.handleLarge)
	m.HandleFunc("GET /api/v1/slow", a.handleSlow)
	m.HandleFunc("GET /api/v1/sse", a.handleSSE)
	m.HandleFunc("GET /api/v1/http2", a.handleHTTP2)

	m.HandleFunc("GET /api/v1/anti/proxy-check", a.handleProxyCheck)
	m.HandleFunc("GET /api/v1/anti/ua-check", a.handleUACheck)
	m.HandleFunc("GET /api/v1/anti/header-sign", a.handleHeaderSign)
	m.HandleFunc("GET /api/v1/anti/mtls-info", a.handleMTLSInfo)
	m.HandleFunc("GET /api/v1/cors/restricted", a.handleCORSRestricted)

	wssrv.Register(m)
	a.registerWebRoutes(m)
}

// Handler returns the full HTTP handler: CLI control plane bypasses CORS/records,
// business routes go through records middleware + CORS middleware + mux.
func (a *App) Handler() http.Handler {
	business := a.recordsMiddleware(a.corsMiddleware(a.mux))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/cli/") {
			a.cliServer.ServeHTTP(w, r)
			return
		}
		business.ServeHTTP(w, r)
	})
}

func (a *App) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			origin := "*"
			if r.URL.Path == "/api/v1/cors/restricted" {
				origin = "https://allowed.example"
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			if reqHdrs := r.Header.Get("Access-Control-Request-Headers"); reqHdrs != "" {
				h.Set("Access-Control-Allow-Headers", reqHdrs)
			} else {
				h.Set("Access-Control-Allow-Headers", "*")
			}
			h.Set("Access-Control-Expose-Headers", "*")
			if r.Method == http.MethodOptions {
				// Preflight (or bare OPTIONS on non-echo endpoints) returns 204 directly;
				// explicit OPTIONS on /api/v1/echo without Access-Control-Request-Method reaches echo.
				if r.Header.Get("Access-Control-Request-Method") != "" || r.URL.Path != "/api/v1/echo" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// HTTPHandler wraps h for cleartext HTTP/1.1 + h2c prior-knowledge support.
func HTTPHandler(h http.Handler) http.Handler {
	return h2c.NewHandler(h, &http2.Server{})
}

// WrapGRPC returns a handler that routes HTTP/2 gRPC requests to gs and the rest to h.
func WrapGRPC(h http.Handler, gs *grpc.Server) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			gs.ServeHTTP(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// LoadTLSConfig builds a TLS config for the HTTPS or mTLS listener.
func LoadTLSConfig(certDir string, mtls bool) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(filepath.Join(certDir, "server.crt"), filepath.Join(certDir, "server.key"))
	if err != nil {
		return nil, fmt.Errorf("load server cert: %w", err)
	}
	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"h2", "http/1.1"},
		MinVersion:   tls.VersionTLS12,
	}
	if mtls {
		caPEM, err := os.ReadFile(filepath.Join(certDir, "ca.crt"))
		if err != nil {
			return nil, fmt.Errorf("read ca.crt: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("invalid ca.crt PEM")
		}
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		cfg.ClientCAs = pool
	}
	return cfg, nil
}

// ResolveCertDir returns an explicit cert dir or searches upward for src/shared/certs.
func ResolveCertDir(explicit string) string {
	if explicit != "" {
		return explicit
	}
	starts := []string{}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, start := range starts {
		for dir := start; ; dir = filepath.Dir(dir) {
			candidate := filepath.Join(dir, "src", "shared", "certs")
			if _, err := os.Stat(filepath.Join(candidate, "ca.crt")); err == nil {
				return candidate
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return filepath.Join("src", "shared", "certs")
}
