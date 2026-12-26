package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	maxInvokeBodyBytes = 1 << 20
)

// CommandError describes a failed invoke command result.
type CommandError struct {
	Status  int
	Code    string
	Message string
}

func (e *CommandError) Error() string { return e.Message }

// CommandFunc executes one invoke command with decoded args.
type CommandFunc func(args map[string]any) (any, *CommandError)

// Capability describes one invoke command for AI agent / MCP discovery.
type Capability struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Summary     string `json:"summary"`
	ArgsExample string `json:"argsExample"`
	LocalOnly   bool   `json:"localOnly"`
}

// ServerOptions configures the CLI control-plane HTTP handler.
type ServerOptions struct {
	Name     string
	Version  string
	Profile  string
	Records  *RecordRing
	Commands map[string]CommandFunc
	// Catalog describes extra Commands entries for /cli/v1/capabilities.
	Catalog []Capability
	Logger  *log.Logger
}

// Server serves GET /cli/v1/status and POST /cli/v1/invoke.
type Server struct {
	cfg          Config
	name         string
	version      string
	profile      string
	records      *RecordRing
	commands     map[string]CommandFunc
	commandOrder []string
	catalog      []Capability
	logger       *log.Logger
}

// NewServer builds a control-plane handler with built-in and extra commands.
func NewServer(cfg Config, opts ServerOptions) *Server {
	records := opts.Records
	if records == nil {
		records = NewRecordRing(DefaultRecordCapacity)
	}
	logger := opts.Logger
	if logger == nil {
		logger = log.Default()
	}
	profile := opts.Profile
	if profile == "" {
		profile = cfg.Profile
	}
	if profile == "" {
		profile = DefaultProfile()
	}
	name := opts.Name
	if name == "" {
		name = "dingdong-mobile-range"
	}
	s := &Server{
		cfg:      cfg,
		name:     name,
		version:  opts.Version,
		profile:  profile,
		records:  records,
		commands: map[string]CommandFunc{},
		logger:   logger,
	}
	s.commands["status"] = func(map[string]any) (any, *CommandError) {
		return s.statusResult(), nil
	}
	s.commands["records"] = s.cmdRecords
	s.commands["records_reset"] = s.cmdRecordsReset
	for name, fn := range opts.Commands {
		s.commands[name] = fn
	}
	canonical := []string{"status", "health", "scenarios", "records", "records_reset"}
	seen := map[string]bool{}
	for _, name := range canonical {
		if _, ok := s.commands[name]; ok {
			s.commandOrder = append(s.commandOrder, name)
			seen[name] = true
		}
	}
	var extras []string
	for name := range s.commands {
		if !seen[name] {
			extras = append(extras, name)
		}
	}
	sort.Strings(extras)
	s.commandOrder = append(s.commandOrder, extras...)
	s.catalog = append(builtinCatalog(), opts.Catalog...)
	return s
}

// builtinCatalog describes the built-in commands for /cli/v1/capabilities.
func builtinCatalog() []Capability {
	return []Capability{
		{Name: "status", Category: "core", Summary: "服务状态与命令清单", ArgsExample: "{}"},
		{Name: "records", Category: "records", Summary: "请求记录（检查台）", ArgsExample: "{\"limit\":50}"},
		{Name: "records_reset", Category: "records", Summary: "清空请求记录", ArgsExample: "{}"},
	}
}

// capabilitiesResult is the GET /cli/v1/capabilities payload (AI agent / MCP discovery).
func (s *Server) capabilitiesResult() map[string]any {
	commands := make([]Capability, 0, len(s.catalog))
	seen := map[string]bool{}
	for _, entry := range s.catalog {
		if seen[entry.Name] {
			continue
		}
		if _, ok := s.commands[entry.Name]; !ok {
			continue
		}
		seen[entry.Name] = true
		commands = append(commands, entry)
	}
	return map[string]any{"version": 1, "commands": commands}
}

// Records returns the shared record ring.
func (s *Server) Records() *RecordRing { return s.records }

// Config returns the effective CLI config copy.
func (s *Server) Config() Config { return s.cfg }

func (s *Server) statusResult() map[string]any {
	cmds := append([]string(nil), s.commandOrder...)
	return map[string]any{
		"name":       s.name,
		"version":    s.version,
		"profile":    s.profile,
		"cliEnabled": s.cfg.Enabled,
		"commands":   cmds,
	}
}

func (s *Server) cmdRecords(args map[string]any) (any, *CommandError) {
	limit, hasLimit, cerr := argInt(args, "limit")
	if cerr != nil {
		return nil, cerr
	}
	if hasLimit && limit < 0 {
		return nil, badRequest("limit 必须为非负整数")
	}
	total := s.records.Count()
	var records []Record
	if hasLimit && limit > 0 {
		records = s.records.List(limit)
	} else {
		records = s.records.List(0)
	}
	return map[string]any{
		"count":    len(records),
		"total":    total,
		"capacity": s.records.Capacity(),
		"records":  records,
	}, nil
}

func (s *Server) cmdRecordsReset(map[string]any) (any, *CommandError) {
	cleared := s.records.Reset()
	return map[string]any{"cleared": cleared, "count": 0}, nil
}

func argInt(args map[string]any, key string) (int, bool, *CommandError) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, false, badRequest(key + " 必须为整数")
		}
		if v > float64(math.MaxInt32) || v < float64(math.MinInt32) {
			return 0, false, badRequest(key + " 超出范围")
		}
		return int(v), true, nil
	case int:
		return v, true, nil
	case int64:
		return int(v), true, nil
	default:
		return 0, false, badRequest(key + " 必须为整数")
	}
}

func badRequest(msg string) *CommandError {
	return &CommandError{Status: http.StatusBadRequest, Code: "bad_request", Message: msg}
}

func commandFailed(msg string) *CommandError {
	return &CommandError{Status: http.StatusUnprocessableEntity, Code: "command_failed", Message: msg}
}

// ServeHTTP implements the /cli/v1/* control-plane handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	command := auditCommandForPath(r.URL.Path)
	decision := CheckAccess(s.cfg, r)
	if !decision.Allowed {
		s.audit(command, decision.Source, false, decision.Code, start)
		writeCLIError(w, decision.Status, decision.Code, decision.Message)
		return
	}
	source := decision.Source

	switch r.URL.Path {
	case "/cli/v1/status":
		command = "status"
		if r.Method != http.MethodGet {
			s.audit(command, source, false, "bad_request", start)
			writeCLIError(w, http.StatusMethodNotAllowed, "bad_request", "仅支持 GET /cli/v1/status")
			return
		}
		writeCLIJSON(w, http.StatusOK, map[string]any{"ok": true, "result": s.statusResult()})
		s.audit(command, source, true, "", start)
	case "/cli/v1/capabilities":
		command = "capabilities"
		if r.Method != http.MethodGet {
			s.audit(command, source, false, "bad_request", start)
			writeCLIError(w, http.StatusMethodNotAllowed, "bad_request", "仅支持 GET /cli/v1/capabilities")
			return
		}
		writeCLIJSON(w, http.StatusOK, map[string]any{"ok": true, "result": s.capabilitiesResult()})
		s.audit(command, source, true, "", start)
	case "/cli/v1/invoke":
		command = "invoke"
		if r.Method != http.MethodPost {
			s.audit(command, source, false, "bad_request", start)
			writeCLIError(w, http.StatusMethodNotAllowed, "bad_request", "仅支持 POST /cli/v1/invoke")
			return
		}
		s.handleInvoke(w, r, &command, source, start)
	default:
		s.audit(command, source, false, "not_found", start)
		writeCLIError(w, http.StatusNotFound, "not_found", "未知 CLI 控制面端点")
	}
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request, command *string, source string, start time.Time) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxInvokeBodyBytes))
	if err != nil {
		s.audit(*command, source, false, "bad_request", start)
		writeCLIError(w, http.StatusBadRequest, "bad_request", "读取请求体失败或超出 1 MiB 上限")
		return
	}
	if len(bytes.TrimSpace(body)) == 0 {
		s.audit(*command, source, false, "bad_request", start)
		writeCLIError(w, http.StatusBadRequest, "bad_request", "请求体不能为空")
		return
	}
	var req struct {
		Command string         `json:"command"`
		Args    map[string]any `json:"args"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.audit(*command, source, false, "bad_request", start)
		writeCLIError(w, http.StatusBadRequest, "bad_request", "请求体不是合法 JSON 对象")
		return
	}
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		s.audit(*command, source, false, "bad_request", start)
		writeCLIError(w, http.StatusBadRequest, "bad_request", "缺少 command")
		return
	}
	*command = cmd
	if req.Args == nil {
		req.Args = map[string]any{}
	}
	fn, ok := s.commands[cmd]
	if !ok {
		s.audit(cmd, source, false, "unknown_command", start)
		writeCLIError(w, http.StatusNotFound, "unknown_command", fmt.Sprintf("未知命令：%s", cmd))
		return
	}
	result, cmdErr := fn(req.Args)
	if cmdErr != nil {
		status := cmdErr.Status
		if status == 0 {
			status = http.StatusBadRequest
		}
		code := cmdErr.Code
		if code == "" {
			code = "command_failed"
		}
		s.audit(cmd, source, false, code, start)
		writeCLIError(w, status, code, cmdErr.Message)
		return
	}
	writeCLIJSON(w, http.StatusOK, map[string]any{"ok": true, "result": result})
	s.audit(cmd, source, true, "", start)
}

func auditCommandForPath(path string) string {
	switch path {
	case "/cli/v1/status":
		return "status"
	case "/cli/v1/invoke":
		return "invoke"
	case "/cli/v1/capabilities":
		return "capabilities"
	default:
		return "unknown"
	}
}

func (s *Server) audit(command, source string, ok bool, errCode string, start time.Time) {
	if command == "" {
		command = "-"
	}
	if source == "" {
		source = "-"
	}
	if errCode == "" {
		errCode = "-"
	}
	s.logger.Printf("cli_audit command=%s source=%s ok=%t errorCode=%s durationMs=%d",
		command, source, ok, errCode, time.Since(start).Milliseconds())
}

func writeCLIJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeCLIError(w http.ResponseWriter, status int, code, message string) {
	writeCLIJSON(w, status, map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}
