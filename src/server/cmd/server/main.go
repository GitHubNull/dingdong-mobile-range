package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"dingdong-mobile-range/server/internal/cli"
	"dingdong-mobile-range/server/internal/grpcsrv"
	"dingdong-mobile-range/server/internal/httpserver"
	"golang.org/x/net/http2"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && cli.IsSubcommand(args[0]) {
		os.Exit(cli.Run(args, os.Stdin, os.Stdout, os.Stderr))
	}

	host := flag.String("host", "0.0.0.0", "监听地址（默认 0.0.0.0）")
	httpPort := flag.Int("http-port", 18081, "HTTP(h2c) 端口")
	httpsPort := flag.Int("https-port", 18443, "HTTPS/TLS 端口")
	mtlsPort := flag.Int("mtls-port", 18444, "mTLS 双向认证端口")
	certDirFlag := flag.String("cert-dir", "", "证书目录（默认向上查找 src/shared/certs）")
	cliMode := flag.String("cli", "", "CLI 控制面开关：auto|on|off（默认按构建环境：dev 开 / prod 关）")
	cliConfig := flag.String("cli-config", "", "CLI 配置 YAML 路径（默认 <UserConfigDir>/dingdong/mobile-range/cli.yaml）")
	cliToken := flag.String("cli-token", "", "CLI 远程访问 token（去空白后至少 16 字符）")
	cliTokenFile := flag.String("cli-token-file", "", "从文件读取 CLI 远程访问 token")
	cliRemote := flag.Bool("cli-remote", false, "允许非回环地址访问 CLI 控制面（需要有效 token）")
	flag.Parse()

	remoteExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "cli-remote" {
			remoteExplicit = true
		}
	})
	var remotePtr *bool
	if remoteExplicit {
		remotePtr = cliRemote
	}
	cliCfg, err := cli.Resolve(cli.Options{
		CLIMode:    *cliMode,
		ConfigPath: *cliConfig,
		Token:      *cliToken,
		TokenFile:  *cliTokenFile,
		Remote:     remotePtr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "CLI 配置校验失败: %v\n", err)
		os.Exit(2)
	}
	records := cli.NewRecordRing(cli.DefaultRecordCapacity)

	certDir := httpserver.ResolveCertDir(*certDirFlag)
	httpsCfg, err := httpserver.LoadTLSConfig(certDir, false)
	if err != nil {
		log.Fatalf("加载 HTTPS 证书失败 (%s): %v", certDir, err)
	}
	mtlsCfg, err := httpserver.LoadTLSConfig(certDir, true)
	if err != nil {
		log.Fatalf("加载 mTLS 证书失败 (%s): %v", certDir, err)
	}

	plainApp := httpserver.NewAppWithOptions(false, httpserver.AppOptions{CLIConfig: &cliCfg, Records: records})
	mtlsApp := httpserver.NewAppWithOptions(true, httpserver.AppOptions{CLIConfig: &cliCfg, Records: records})
	log.Printf("[dingdong-mobile-range] CLI 控制面 enabled=%t remoteEnabled=%t profile=%s",
		cliCfg.Enabled, cliCfg.RemoteEnabled, cliCfg.Profile)
	grpcServer := grpcsrv.NewServer()
	defer grpcServer.Stop()

	httpsHandler := httpserver.WrapGRPC(plainApp.Handler(), grpcServer)
	mtlsHandler := httpserver.WrapGRPC(mtlsApp.Handler(), grpcServer)

	servers := []*http.Server{
		{Addr: fmt.Sprintf("%s:%d", *host, *httpPort), Handler: httpserver.HTTPHandler(plainApp.Handler())},
		{Addr: fmt.Sprintf("%s:%d", *host, *httpsPort), Handler: httpsHandler, TLSConfig: httpsCfg},
		{Addr: fmt.Sprintf("%s:%d", *host, *mtlsPort), Handler: mtlsHandler, TLSConfig: mtlsCfg},
	}

	listeners := make([]net.Listener, 0, len(servers))
	for i, srv := range servers {
		ln, err := net.Listen("tcp", srv.Addr)
		if err != nil {
			closeListeners(listeners)
			log.Fatalf("监听失败 %s: %v", srv.Addr, err)
		}
		if srv.TLSConfig != nil {
			ln = tls.NewListener(ln, srv.TLSConfig)
		}
		listeners = append(listeners, ln)
		protocols := "HTTP/1.1 + h2c"
		if i == 1 {
			protocols = "HTTPS(TLS1.2/1.3, ALPN h2/http1.1) REST+WSS+gRPC"
		} else if i == 2 {
			protocols = "mTLS(RequireAndVerifyClientCert, ALPN h2/http1.1) REST+WSS+gRPC"
		}
		log.Printf("[dingdong-mobile-range] 监听 %s | %s | 证书目录 %s", ln.Addr(), protocols, certDir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	for i, srv := range servers {
		if srv.TLSConfig != nil {
			if err := http2.ConfigureServer(srv, &http2.Server{}); err != nil {
				closeListeners(listeners)
				log.Fatalf("配置 HTTP/2 失败: %v", err)
			}
		}
		wg.Add(1)
		go func(s *http.Server, ln net.Listener) {
			defer wg.Done()
			if err := s.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("HTTP 服务异常退出 %s: %v", s.Addr, err)
				stop()
			}
		}(srv, listeners[i])
	}

	<-ctx.Done()
	log.Println("[dingdong-mobile-range] 收到退出信号，正在优雅关闭三个监听端口...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(shutdownCtx)
	}
	grpcServer.GracefulStop()
	wg.Wait()
	log.Println("[dingdong-mobile-range] 已退出")
}

func closeListeners(lns []net.Listener) {
	for _, ln := range lns {
		_ = ln.Close()
	}
}
