package cli

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// DefaultEndpoint is the default range server endpoint for the CLI client.
	DefaultEndpoint = "http://127.0.0.1:18081"
	// DefaultTimeoutMs is the default request timeout in milliseconds.
	DefaultTimeoutMs = 15000

	maxClientResponseBytes = 64 << 20
)

var knownSubcommands = []string{
	"doctor", "info", "status", "scenarios", "records",
	"records_reset", "request", "invoke", "token", "help",
}

// IsSubcommand reports whether name is a known CLI client subcommand.
func IsSubcommand(name string) bool {
	for _, sub := range knownSubcommands {
		if sub == name {
			return true
		}
	}
	return false
}

// Run executes the CLI client entry and returns the process exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	args = NormalizeArgs(args)
	if len(args) == 0 {
		return fail(stderr, false, 2, "bad_request", "缺少子命令")
	}
	sub := args[0]
	if !IsSubcommand(sub) {
		return fail(stderr, false, 2, "unknown_command", fmt.Sprintf("未知子命令：%s", sub))
	}
	rest := args[1:]
	switch sub {
	case "status":
		return cmdStatus(rest, stdout, stderr)
	case "scenarios":
		return cmdInvokeSimple("scenarios", rest, stdout, stderr)
	case "records":
		return cmdRecords(rest, stdout, stderr)
	case "records_reset":
		return cmdInvokeSimple("records_reset", rest, stdout, stderr)
	case "invoke":
		return cmdInvoke(rest, stdin, stdout, stderr)
	case "request":
		return cmdRequest(rest, stdin, stdout, stderr)
	case "info":
		return cmdInfo(rest, stdout, stderr)
	case "doctor":
		return cmdDoctor(rest, stdout, stderr)
	case "token":
		return cmdToken(rest, stdout, stderr)
	case "help":
		return cmdHelp(rest, stdout, stderr)
	default:
		return fail(stderr, false, 2, "unknown_command", fmt.Sprintf("未知子命令：%s", sub))
	}
}

type clientOptions struct {
	endpoint   string
	token      string
	tokenFile  string
	pretty     bool
	timeoutMs  int
	caPath     string
	insecure   bool
	clientCert string
	clientKey  string
}

type apiClient struct {
	endpoint   string
	token      string
	httpClient *http.Client
}

type apiResult struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func newClientFlagSet(name string, opts *clientOptions, extra func(*flag.FlagSet)) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.endpoint, "endpoint", "", "")
	fs.StringVar(&opts.endpoint, "e", "", "")
	fs.StringVar(&opts.token, "token", "", "")
	fs.StringVar(&opts.tokenFile, "token-file", "", "")
	fs.BoolVar(&opts.pretty, "pretty", false, "")
	fs.IntVar(&opts.timeoutMs, "timeout-ms", DefaultTimeoutMs, "")
	fs.StringVar(&opts.caPath, "ca", "", "")
	fs.BoolVar(&opts.insecure, "insecure", false, "")
	fs.StringVar(&opts.clientCert, "client-cert", "", "")
	fs.StringVar(&opts.clientKey, "client-key", "", "")
	if extra != nil {
		extra(fs)
	}
	return fs
}

func parseClientCommand(sub string, args []string, extra func(*flag.FlagSet)) ([]string, *flag.FlagSet, clientOptions, error) {
	var opts clientOptions
	fs := newClientFlagSet("dingdong-"+sub, &opts, extra)
	positional, err := parseMixedFlags(fs, args)
	if err != nil {
		return nil, fs, opts, err
	}
	return positional, fs, opts, nil
}

// parseMixedFlags allows flags before/after positional arguments.
func parseMixedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			name := strings.TrimLeft(a, "-")
			if name == "" {
				positional = append(positional, a)
				continue
			}
			key := name
			hasEq := false
			if idx := strings.Index(name, "="); idx >= 0 {
				key = name[:idx]
				hasEq = true
			}
			f := fs.Lookup(key)
			if f == nil {
				return nil, fmt.Errorf("未知参数：%s", a)
			}
			if hasEq || flagIsBool(f) {
				flagArgs = append(flagArgs, a)
				continue
			}
			if i+1 >= len(args) {
				return nil, fmt.Errorf("参数 %s 缺少取值", a)
			}
			flagArgs = append(flagArgs, a, args[i+1])
			i++
			continue
		}
		positional = append(positional, a)
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	return positional, nil
}

func flagIsBool(f *flag.Flag) bool {
	if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok {
		return bf.IsBoolFlag()
	}
	return false
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

func newAPIClient(opts clientOptions, getenv func(string) string) (*apiClient, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	endpoint, err := resolveEndpoint(opts.endpoint, getenv)
	if err != nil {
		return nil, err
	}
	token, err := resolveToken(opts.token, opts.tokenFile, getenv)
	if err != nil {
		return nil, err
	}
	hc, err := buildHTTPClient(opts)
	if err != nil {
		return nil, err
	}
	return &apiClient{endpoint: endpoint, token: token, httpClient: hc}, nil
}

func resolveEndpoint(flagVal string, getenv func(string) string) (string, error) {
	ep := strings.TrimSpace(flagVal)
	if ep == "" {
		ep = strings.TrimSpace(getenv("DINGDONG_CLI_ENDPOINT"))
	}
	if ep == "" {
		ep = DefaultEndpoint
	}
	ep = strings.TrimRight(ep, "/")
	u, err := url.Parse(ep)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("endpoint 无效：%q（示例 %s）", ep, DefaultEndpoint)
	}
	return ep, nil
}

func resolveToken(tokenFlag, tokenFileFlag string, getenv func(string) string) (string, error) {
	if tok := strings.TrimSpace(tokenFlag); tok != "" {
		return tok, nil
	}
	if tokenFileFlag != "" {
		data, err := os.ReadFile(tokenFileFlag)
		if err != nil {
			return "", fmt.Errorf("读取 token 文件失败: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	if tok := strings.TrimSpace(getenv("DINGDONG_CLI_TOKEN")); tok != "" {
		return tok, nil
	}
	if p := strings.TrimSpace(getenv("DINGDONG_CLI_TOKEN_FILE")); p != "" {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("读取 DINGDONG_CLI_TOKEN_FILE 失败: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return "", nil
}

func buildHTTPClient(opts clientOptions) (*http.Client, error) {
	if opts.timeoutMs <= 0 {
		return nil, fmt.Errorf("--timeout-ms 必须大于 0")
	}
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if opts.caPath != "" {
		pemData, err := os.ReadFile(opts.caPath)
		if err != nil {
			return nil, fmt.Errorf("读取 CA 文件失败: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("CA 文件不含有效 PEM 证书")
		}
		tlsCfg.RootCAs = pool
	}
	if opts.insecure {
		tlsCfg.InsecureSkipVerify = true
	}
	if opts.clientCert != "" || opts.clientKey != "" {
		if opts.clientCert == "" || opts.clientKey == "" {
			return nil, fmt.Errorf("--client-cert 与 --client-key 必须同时提供")
		}
		cert, err := tls.LoadX509KeyPair(opts.clientCert, opts.clientKey)
		if err != nil {
			return nil, fmt.Errorf("加载客户端证书失败: %w", err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}
	transport.TLSClientConfig = tlsCfg
	return &http.Client{
		Transport: transport,
		Timeout:   time.Duration(opts.timeoutMs) * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func (c *apiClient) doRequest(method, path string, body []byte, contentType string, withAuth bool) (*apiResult, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.endpoint+path, reader)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if withAuth && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxClientResponseBytes))
	if err != nil {
		return nil, err
	}
	return &apiResult{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Body: data}, nil
}

func (c *apiClient) callCLI(method, path string, payload any) (*apiResult, error) {
	var body []byte
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = data
	}
	return c.doRequest(method, path, body, "application/json", true)
}

func (c *apiClient) invoke(stdout, stderr io.Writer, pretty bool, command string, args map[string]any) int {
	if args == nil {
		args = map[string]any{}
	}
	res, err := c.callCLI(http.MethodPost, "/cli/v1/invoke", map[string]any{
		"command": command,
		"args":    args,
	})
	if err != nil {
		return transportFailure(stderr, pretty, err)
	}
	return printServerResponse(stdout, stderr, pretty, res.StatusCode, res.Body)
}

type serverCallError struct {
	code    string
	message string
	exit    int
}

func (e *serverCallError) Error() string { return e.message }

func callAndDecode(c *apiClient, method, path string, payload any) (map[string]any, *serverCallError) {
	res, err := c.callCLI(method, path, payload)
	if err != nil {
		code, msg, exit := classifyTransport(err)
		return nil, &serverCallError{code: code, message: msg, exit: exit}
	}
	return decodeEnvelope(res.StatusCode, res.Body)
}

func decodeEnvelope(status int, body []byte) (map[string]any, *serverCallError) {
	if status >= 200 && status < 300 {
		var env map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(body), &env); err != nil {
			return nil, &serverCallError{code: "invalid_response", message: "服务端响应不是合法 JSON", exit: 1}
		}
		ok, _ := env["ok"].(bool)
		if !ok {
			return nil, &serverCallError{code: "invalid_response", message: "服务端响应缺少成功标记", exit: 1}
		}
		result, _ := env["result"].(map[string]any)
		if result == nil {
			result = map[string]any{}
		}
		return result, nil
	}
	code, msg, exit := classifyHTTPFailure(status, body)
	return nil, &serverCallError{code: code, message: msg, exit: exit}
}

func printServerResponse(stdout, stderr io.Writer, pretty bool, status int, body []byte) int {
	if status >= 200 && status < 300 {
		var env map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(body), &env); err == nil {
			if ok, _ := env["ok"].(bool); ok {
				writeJSONOut(stdout, pretty, env)
				return 0
			}
		} else {
			return fail(stderr, pretty, 1, "invalid_response", "服务端响应不是合法 JSON")
		}
	}
	code, msg, exit := classifyHTTPFailure(status, body)
	return fail(stderr, pretty, exit, code, msg)
}

func classifyHTTPFailure(status int, body []byte) (string, string, int) {
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	code, msg := "", ""
	if json.Unmarshal(bytes.TrimSpace(body), &env) == nil {
		code, msg = env.Error.Code, env.Error.Message
	}
	if code == "" {
		code = fmt.Sprintf("http_%d", status)
		txt := strings.TrimSpace(string(body))
		if len(txt) > 300 {
			txt = txt[:300]
		}
		msg = txt
	}
	if msg == "" {
		msg = fmt.Sprintf("服务端返回 HTTP %d", status)
	}
	return code, msg, exitCodeFor(status, code)
}

func exitCodeFor(status int, code string) int {
	switch code {
	case "unauthorized", "forbidden", "origin_forbidden", "cli_disabled":
		return 3
	case "unknown_command", "bad_request":
		return 2
	case "command_failed":
		return 1
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return 3
	}
	if status == http.StatusBadRequest {
		return 2
	}
	return 1
}

func classifyTransport(err error) (string, string, int) {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", "请求超时: " + err.Error(), 4
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout", "请求超时: " + err.Error(), 4
	}
	return "connection_failed", "无法连接服务端: " + err.Error(), 4
}

func transportFailure(stderr io.Writer, pretty bool, err error) int {
	code, msg, exit := classifyTransport(err)
	return fail(stderr, pretty, exit, code, msg)
}

func newClientOrFail(opts clientOptions, stderr io.Writer) (*apiClient, int) {
	c, err := newAPIClient(opts, os.Getenv)
	if err != nil {
		return nil, fail(stderr, opts.pretty, 2, "bad_request", err.Error())
	}
	return c, 0
}

func writeJSONOut(w io.Writer, pretty bool, v any) {
	var data []byte
	var err error
	if pretty {
		data, err = json.MarshalIndent(v, "", "  ")
	} else {
		data, err = json.Marshal(v)
	}
	if err != nil {
		data = []byte(`{"ok":false,"error":{"code":"encode_failed","message":"JSON 编码失败"}}`)
	}
	_, _ = w.Write(append(data, '\n'))
}

func fail(stderr io.Writer, pretty bool, exit int, code, message string) int {
	writeJSONOut(stderr, pretty, map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
	return exit
}
