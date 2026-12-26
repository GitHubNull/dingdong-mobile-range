package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDeriveInputSchema(t *testing.T) {
	schema := deriveInputSchema(`{"limit": 20, "query": "x", "ok": true}`)
	props := schema["properties"].(map[string]any)
	if props["limit"].(map[string]any)["type"] != "number" {
		t.Fatalf("limit type: %v", props["limit"])
	}
	if props["query"].(map[string]any)["type"] != "string" {
		t.Fatalf("query type: %v", props["query"])
	}
	if schema["additionalProperties"] != true {
		t.Fatalf("additionalProperties: %v", schema["additionalProperties"])
	}
	fallback := deriveInputSchema("not json")
	if _, has := fallback["properties"]; has {
		t.Fatalf("fallback should have no properties: %v", fallback)
	}
}

func TestBuildToolLocalOnlyMarker(t *testing.T) {
	entry := buildTool(map[string]any{
		"name": "export_logs", "category": "logs", "summary": "导出日志",
		"argsExample": `{"days":3}`, "localOnly": true,
	})
	if entry == nil {
		t.Fatal("nil entry")
	}
	description := entry.Definition["description"].(string)
	if !strings.HasPrefix(description, "[仅本机回环可调]") {
		t.Fatalf("missing localOnly marker: %s", description)
	}
	if !strings.Contains(description, "[logs]") || !strings.Contains(description, "参数示例:") {
		t.Fatalf("description missing parts: %s", description)
	}
}

func TestBuildToolsFilters(t *testing.T) {
	catalog := map[string]any{"commands": []any{
		map[string]any{"name": "a", "category": "vpn", "summary": "a", "argsExample": "{}"},
		map[string]any{"name": "b", "category": "logs", "summary": "b", "argsExample": "{}"},
		map[string]any{"name": "c", "category": "vpn", "summary": "c", "argsExample": "{}"},
	}}
	onlyVPN := buildTools(catalog, []string{"vpn"}, nil)
	if len(onlyVPN) != 2 {
		t.Fatalf("category filter: %d", len(onlyVPN))
	}
	withoutC := buildTools(catalog, nil, []string{"c"})
	if len(withoutC) != 2 {
		t.Fatalf("exclude filter: %d", len(withoutC))
	}
}

func TestTruncateTextUTF8Safe(t *testing.T) {
	text := strings.Repeat("中", 100)
	out := truncateText(text, 10)
	if !strings.Contains(out, "[truncated, total=") {
		t.Fatalf("missing truncation marker: %s", out)
	}
	prefix := strings.Split(out, "\n")[0]
	if !json.Valid([]byte(`"` + prefix + `"`)) {
		t.Fatalf("truncation split a UTF-8 sequence: %q", prefix)
	}
}

type fakeBridge struct {
	failOn string
}

func (b *fakeBridge) capabilities(context.Context) (map[string]any, *mcpError) {
	return map[string]any{"version": 1, "commands": []any{
		map[string]any{"name": "status", "category": "core", "summary": "状态", "argsExample": "{}"},
		map[string]any{"name": "fail_cmd", "category": "core", "summary": "失败", "argsExample": "{}"},
	}}, nil
}

func (b *fakeBridge) invoke(_ context.Context, command string, _ map[string]any) (any, *mcpError) {
	if command == "fail_cmd" {
		return nil, &mcpError{"boom", "it broke"}
	}
	return map[string]any{"echo": command}, nil
}

func roundtrip(t *testing.T, s *server, lines string) []map[string]any {
	t.Helper()
	var out strings.Builder
	if err := serve(context.Background(), s, strings.NewReader(lines), &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	responses := make([]map[string]any, 0)
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var resp map[string]any
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("bad response line %q: %v", line, err)
		}
		responses = append(responses, resp)
	}
	return responses
}

func TestProtocolHandshakeAndTools(t *testing.T) {
	s := &server{bridge: &fakeBridge{}, config: serverConfig{serverName: "test", serverVersion: "0", maxResultBytes: 4096}}
	responses := roundtrip(t, s,
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n"+
			"{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"+
			"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n")
	if len(responses) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	result := responses[0]["result"].(map[string]any)
	if result["protocolVersion"] != protocolVersion {
		t.Fatalf("protocolVersion: %v", result["protocolVersion"])
	}
	tools := responses[1]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools: %d", len(tools))
	}
}

func TestProtocolCallAndErrors(t *testing.T) {
	s := &server{bridge: &fakeBridge{}, config: serverConfig{serverName: "test", serverVersion: "0", maxResultBytes: 4096}}
	responses := roundtrip(t, s,
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"status\",\"arguments\":{}}}\n"+
			"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"fail_cmd\"}}\n"+
			"{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"nope\"}}\n"+
			"not json\n"+
			"{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"resources/list\"}\n")
	if len(responses) != 5 {
		t.Fatalf("expected 5 responses, got %d", len(responses))
	}
	ok := responses[0]["result"].(map[string]any)
	if ok["isError"] != false || ok["structuredContent"].(map[string]any)["echo"] != "status" {
		t.Fatalf("call ok: %v", ok)
	}
	failed := responses[1]["result"].(map[string]any)
	if failed["isError"] != true {
		t.Fatalf("business error should set isError: %v", failed)
	}
	text := failed["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "boom: it broke") {
		t.Fatalf("error text: %s", text)
	}
	if responses[2]["error"].(map[string]any)["code"].(float64) != float64(codeInvalidParams) {
		t.Fatalf("unknown tool: %v", responses[2])
	}
	if responses[3]["error"].(map[string]any)["code"].(float64) != float64(codeParseError) {
		t.Fatalf("parse error: %v", responses[3])
	}
	if responses[4]["error"].(map[string]any)["code"].(float64) != float64(codeMethodNotFound) {
		t.Fatalf("method not found: %v", responses[4])
	}
}
