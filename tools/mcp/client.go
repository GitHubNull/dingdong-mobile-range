package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Options mirrors the dingdong-mobile-range CLI connection flags.
type Options struct {
	Endpoint  string
	Token     string
	TokenFile string
	Timeout   time.Duration
}

type mcpError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *mcpError) Error() string { return e.Code + ": " + e.Message }

func usageError(code, msg string) *mcpError      { return &mcpError{code, msg} }
func connectionError(code, msg string) *mcpError { return &mcpError{code, msg} }
func serverError(code, msg string) *mcpError     { return &mcpError{code, msg} }

const maxResponseBody = 32 << 20
const userAgent = "dingdong-mobile-range-mcp/0.1.0"
const defaultEndpoint = "http://127.0.0.1:18081"

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.Trim(host, "[]")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func normalizeEndpoint(raw string) (string, bool, *mcpError) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false, usageError("invalid_endpoint", "endpoint cannot be empty")
	}
	trimmed := strings.TrimRight(raw, "/")
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", false, usageError("invalid_endpoint", fmt.Sprintf("invalid endpoint URL: %v", err))
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false, usageError("invalid_endpoint", "endpoint must start with http:// or https://")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", false, usageError("invalid_endpoint", "endpoint must include a host")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", false, usageError("invalid_endpoint", "endpoint must not include a query string or fragment")
	}
	return trimmed, isLoopbackHost(u.Hostname()), nil
}

// resolveToken: --token > --token-file > DINGDONG_RANGE_CLI_TOKEN > DINGDONG_RANGE_CLI_TOKEN_FILE
// > DINGDONG_CLI_TOKEN > DINGDONG_CLI_TOKEN_FILE（共享环境变量仅作 token 兜底）。
func resolveToken(o *Options) (string, *mcpError) {
	if token := strings.TrimSpace(o.Token); token != "" {
		return cleanToken(token)
	}
	if o.TokenFile != "" {
		data, err := os.ReadFile(o.TokenFile)
		if err != nil {
			return "", usageError("token_file_error", fmt.Sprintf("failed to read token file: %v", err))
		}
		if strings.TrimSpace(string(data)) == "" {
			return "", usageError("token_file_error", fmt.Sprintf("token file is empty: %s", o.TokenFile))
		}
		return cleanToken(string(data))
	}
	for _, key := range []string{"DINGDONG_RANGE_CLI_TOKEN", "DINGDONG_CLI_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(key)); token != "" {
			return cleanToken(token)
		}
	}
	if path := strings.TrimSpace(firstEnv("DINGDONG_RANGE_CLI_TOKEN_FILE", "DINGDONG_CLI_TOKEN_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", usageError("token_file_error", fmt.Sprintf("failed to read token file: %v", err))
		}
		return cleanToken(string(data))
	}
	return "", nil
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func cleanToken(raw string) (string, *mcpError) {
	token := strings.TrimSpace(raw)
	if strings.ContainsAny(token, "\r\n\x00") {
		return "", usageError("invalid_token", "token contains invalid control characters")
	}
	return token, nil
}

// Transport resolves the endpoint: --endpoint > DINGDONG_CLI_ENDPOINT > default loopback.
type Transport struct {
	Endpoint string
	Token    string
}

func resolveTransport(o *Options) (*Transport, *mcpError) {
	token, err := resolveToken(o)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimSpace(o.Endpoint)
	if endpoint == "" {
		// 不用桌面端共享的 DINGDONG_CLI_ENDPOINT，避免误连桌面控制面
		endpoint = strings.TrimSpace(os.Getenv("DINGDONG_RANGE_CLI_ENDPOINT"))
	}
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	normalized, loop, nerr := normalizeEndpoint(endpoint)
	if nerr != nil {
		return nil, nerr
	}
	if !loop && token == "" {
		return nil, usageError("token_required", "non-loopback endpoint requires an explicit token (--token, --token-file, DINGDONG_CLI_TOKEN or DINGDONG_CLI_TOKEN_FILE)")
	}
	return &Transport{Endpoint: normalized, Token: token}, nil
}

// Client talks to the mobile-range CLI control service.
type Client struct {
	endpoint string
	token    string
	timeout  time.Duration
	http     *http.Client
}

func newClient(t *Transport, timeout time.Duration) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // never route control traffic through env proxies
	return &Client{
		endpoint: t.Endpoint,
		token:    t.Token,
		timeout:  timeout,
		http:     &http.Client{Timeout: timeout, Transport: transport},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (int, []byte, *mcpError) {
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, usageError("invalid_endpoint", fmt.Sprintf("failed to build request: %v", err))
	}
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, rerr := c.http.Do(req)
	if rerr != nil {
		var netErr net.Error
		if errors.Is(rerr, context.DeadlineExceeded) || os.IsTimeout(rerr) || (errors.As(rerr, &netErr) && netErr.Timeout()) {
			return 0, nil, connectionError("timeout", fmt.Sprintf("request timed out after %d ms", c.timeout.Milliseconds()))
		}
		return 0, nil, connectionError("connection_failed", fmt.Sprintf("request failed: %v", rerr))
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if readErr != nil {
		return 0, nil, connectionError("connection_failed", fmt.Sprintf("response body read failed: %v", readErr))
	}
	if len(data) > maxResponseBody {
		return 0, nil, serverError("invalid_response", "response body too large")
	}
	return resp.StatusCode, data, nil
}

func decodeObject(data []byte) (map[string]any, *mcpError) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, serverError("invalid_response", fmt.Sprintf("invalid JSON response: %v", err))
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, serverError("invalid_response", "expected JSON object response")
	}
	return obj, nil
}

// capabilities fetches GET /cli/v1/capabilities and returns the catalog object.
func (c *Client) capabilities(ctx context.Context) (map[string]any, *mcpError) {
	code, data, err := c.do(ctx, http.MethodGet, "/cli/v1/capabilities", nil)
	if err != nil {
		return nil, err
	}
	obj, derr := decodeObject(data)
	if derr != nil {
		if code < 200 || code >= 300 {
			return nil, httpError(code, data)
		}
		return nil, derr
	}
	if okVal, hasOK := obj["ok"].(bool); hasOK {
		if !okVal {
			return nil, envelopeError(obj)
		}
		if result, ok := obj["result"].(map[string]any); ok {
			obj = result
		}
	}
	if _, ok := obj["commands"].([]any); !ok {
		return nil, serverError("invalid_response", "invalid capabilities response: missing commands array")
	}
	return obj, nil
}

// invoke calls POST /cli/v1/invoke and returns the unwrapped result payload.
func (c *Client) invoke(ctx context.Context, command string, args map[string]any) (any, *mcpError) {
	if args == nil {
		args = map[string]any{}
	}
	body, merr := json.Marshal(map[string]any{"command": command, "args": args})
	if merr != nil {
		return nil, serverError("serialization_error", fmt.Sprintf("failed to encode request: %v", merr))
	}
	code, data, err := c.do(ctx, http.MethodPost, "/cli/v1/invoke", body)
	if err != nil {
		return nil, err
	}
	obj, derr := decodeObject(data)
	if derr != nil {
		if code < 200 || code >= 300 {
			return nil, httpError(code, data)
		}
		return nil, derr
	}
	if okVal, hasOK := obj["ok"].(bool); hasOK {
		if !okVal {
			return nil, envelopeError(obj)
		}
		if result, has := obj["result"]; has {
			return result, nil
		}
		return nil, nil
	}
	if code < 200 || code >= 300 {
		return nil, httpError(code, data)
	}
	return obj, nil
}

func envelopeError(obj map[string]any) *mcpError {
	if errObj, ok := obj["error"].(map[string]any); ok {
		code, _ := errObj["code"].(string)
		message, _ := errObj["message"].(string)
		if code == "" {
			code = "command_failed"
		}
		if message == "" {
			message = "command failed"
		}
		return &mcpError{code, message}
	}
	return serverError("command_failed", "command failed")
}

func httpError(status int, body []byte) *mcpError {
	if obj, err := decodeObject(body); err == nil {
		if _, hasOK := obj["ok"]; hasOK {
			return envelopeError(obj)
		}
		if message, ok := obj["error"].(string); ok && message != "" {
			return &mcpError{fmt.Sprintf("http_%d", status), message}
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 500 {
		text = text[:500] + "..."
	}
	if text == "" {
		text = fmt.Sprintf("HTTP %d", status)
	}
	return &mcpError{fmt.Sprintf("http_%d", status), text}
}
