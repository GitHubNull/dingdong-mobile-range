// dingdong-mobile-range-mcp: MCP stdio server wrapping the mobile-range CLI control plane.
//
// Speaks newline-delimited JSON-RPC 2.0 on stdin/stdout (MCP protocol 2025-06-18).
// Every command from GET /cli/v1/capabilities is exposed as an MCP tool.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

const version = "0.1.0"

type csvFlag []string

func (f *csvFlag) String() string { return strings.Join(*f, ",") }
func (f *csvFlag) Set(value string) error {
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			*f = append(*f, item)
		}
	}
	return nil
}

func main() {
	os.Exit(run())
}

func run() int {
	var opts Options
	var categories, exclude csvFlag
	var timeoutMs int
	var maxResultBytes int
	flag.StringVar(&opts.Endpoint, "endpoint", "", "control-plane base URL (default http://127.0.0.1:18081)")
	flag.StringVar(&opts.Token, "token", "", "Bearer token (prefer --token-file or DINGDONG_CLI_TOKEN)")
	flag.StringVar(&opts.TokenFile, "token-file", "", "Read the bearer token from a file")
	flag.IntVar(&timeoutMs, "timeout-ms", 15000, "request timeout in milliseconds")
	flag.Var(&categories, "category", "only expose tools from these categories (comma-separated)")
	flag.Var(&exclude, "exclude", "exclude these command/tool names (comma-separated)")
	flag.IntVar(&maxResultBytes, "max-result-bytes", 64*1024, "truncate tool result text beyond this many bytes")
	flag.Parse()

	if timeoutMs <= 0 {
		fmt.Fprintln(os.Stderr, "error: --timeout-ms must be greater than 0")
		return 2
	}
	if maxResultBytes <= 0 {
		fmt.Fprintln(os.Stderr, "error: --max-result-bytes must be greater than 0")
		return 2
	}
	opts.Timeout = time.Duration(timeoutMs) * time.Millisecond

	transport, err := resolveTransport(&opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 4
	}
	fmt.Fprintf(os.Stderr, "dingdong-mobile-range-mcp: endpoint=%s\n", transport.Endpoint)

	s := &server{
		bridge: &httpBridge{client: newClient(transport, opts.Timeout)},
		config: serverConfig{
			serverName:     "dingdong-mobile-range-mcp",
			serverVersion:  version,
			categories:     categories,
			exclude:        exclude,
			maxResultBytes: maxResultBytes,
		},
	}
	if err := serve(context.Background(), s, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

// httpBridge adapts Client to the bridge interface.
type httpBridge struct {
	client *Client
}

func (b *httpBridge) capabilities(ctx context.Context) (map[string]any, *mcpError) {
	return b.client.capabilities(ctx)
}

func (b *httpBridge) invoke(ctx context.Context, command string, args map[string]any) (any, *mcpError) {
	return b.client.invoke(ctx, command, args)
}
