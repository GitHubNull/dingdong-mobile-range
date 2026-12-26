package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

const protocolVersion = "2025-06-18"

const (
	codeParseError     = -32700
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

// serverConfig controls tool exposure and result rendering.
type serverConfig struct {
	serverName     string
	serverVersion  string
	categories     []string
	exclude        []string
	maxResultBytes int
}

// bridge abstracts the control-plane transport (testable without HTTP).
type bridge interface {
	capabilities(ctx context.Context) (map[string]any, *mcpError)
	invoke(ctx context.Context, command string, args map[string]any) (any, *mcpError)
}

type server struct {
	bridge bridge
	config serverConfig
	mu     sync.Mutex
	tools  []toolEntry
	loaded bool
}

func (s *server) toolList(ctx context.Context) ([]toolEntry, *mcpError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.tools, nil
	}
	catalog, err := s.bridge.capabilities(ctx)
	if err != nil {
		return nil, err
	}
	s.tools = buildTools(catalog, s.config.categories, s.config.exclude)
	s.loaded = true
	return s.tools, nil
}

func (s *server) initializeResult() map[string]any {
	return map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": s.config.serverName, "version": s.config.serverVersion},
		"instructions":    "每个工具透传 dingdong-mobile-range 靶场控制面的一条命令；参数示例见工具描述。",
	}
}

func (s *server) callTool(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
		return nil, &rpcError{codeInvalidParams, "tools/call requires a non-empty name"}
	}
	entries, berr := s.toolList(ctx)
	if berr != nil {
		return nil, &rpcError{codeInternal, berr.Error()}
	}
	var entry *toolEntry
	for i := range entries {
		if entries[i].ToolName == p.Name {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		return nil, &rpcError{codeInvalidParams, "unknown tool: " + p.Name}
	}
	result, callErr := s.bridge.invoke(ctx, entry.CommandName, p.Arguments)
	if callErr != nil && (callErr.Code == "connection_failed" || callErr.Code == "timeout") {
		// 后端可能已重启并换了命令集：清工具缓存，下次 tools/list 重新拉取
		s.mu.Lock()
		s.loaded = false
		s.mu.Unlock()
	}
	if callErr != nil {
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": callErr.Error()}},
			"isError": true,
		}, nil
	}
	text := truncateText(prettyJSON(result), s.config.maxResultBytes)
	payload := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": false,
	}
	if result != nil {
		payload["structuredContent"] = result
	}
	return payload, nil
}

func prettyJSON(value any) string {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "<serialization failed>"
	}
	return string(raw)
}

func (s *server) handle(ctx context.Context, req *rpcRequest) *rpcResponse {
	id := req.ID
	isNotification := len(id) == 0 || string(id) == "null"
	if isNotification && strings.HasPrefix(req.Method, "notifications/") {
		return nil
	}
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	switch req.Method {
	case "initialize":
		return &rpcResponse{JSONRPC: "2.0", ID: id, Result: s.initializeResult()}
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{}}
	case "tools/list":
		entries, err := s.toolList(ctx)
		if err != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{codeInternal, err.Error()}}
		}
		defs := make([]any, 0, len(entries))
		for _, entry := range entries {
			defs = append(defs, entry.Definition)
		}
		return &rpcResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"tools": defs}}
	case "tools/call":
		result, rpcErr := s.callTool(ctx, req.Params)
		if rpcErr != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: id, Error: rpcErr}
		}
		return &rpcResponse{JSONRPC: "2.0", ID: id, Result: result}
	default:
		if strings.HasPrefix(req.Method, "notifications/") {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{codeMethodNotFound, "method not found: " + req.Method}}
	}
}

// serve runs the NDJSON JSON-RPC loop until EOF on r.
func serve(ctx context.Context, s *server, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	writer := bufio.NewWriter(w)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
			resp := &rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
				Error: &rpcError{codeParseError, "parse error: expected JSON-RPC 2.0 request"}}
			if err := writeLine(writer, resp); err != nil {
				return err
			}
			continue
		}
		resp := s.handle(ctx, &req)
		if resp == nil {
			continue
		}
		if err := writeLine(writer, resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func writeLine(writer *bufio.Writer, resp *rpcResponse) error {
	raw, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("serialize response: %w", err)
	}
	if _, err := writer.Write(append(raw, '\n')); err != nil {
		return err
	}
	return writer.Flush()
}
