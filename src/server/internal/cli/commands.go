package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func cmdStatus(args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand("status", args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "status 不接受位置参数")
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	res, err := c.doRequest(http.MethodGet, "/cli/v1/status", nil, "", true)
	if err != nil {
		return transportFailure(stderr, opts.pretty, err)
	}
	return printServerResponse(stdout, stderr, opts.pretty, res.StatusCode, res.Body)
}

func cmdInvokeSimple(command string, args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand(command, args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", command+" 不接受位置参数")
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	return c.invoke(stdout, stderr, opts.pretty, command, map[string]any{})
}

func cmdRecords(args []string, stdout, stderr io.Writer) int {
	var limit int
	pos, fs, opts, err := parseClientCommand("records", args, func(fs *flag.FlagSet) {
		fs.IntVar(&limit, "limit", 0, "")
	})
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "records 不接受位置参数")
	}
	invokeArgs := map[string]any{}
	if flagWasSet(fs, "limit") {
		if limit < 0 {
			return fail(stderr, opts.pretty, 2, "bad_request", "--limit 必须为非负整数")
		}
		invokeArgs["limit"] = limit
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	return c.invoke(stdout, stderr, opts.pretty, "records", invokeArgs)
}

func cmdInvoke(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var argsRaw string
	pos, fs, opts, err := parseClientCommand("invoke", args, func(fs *flag.FlagSet) {
		fs.StringVar(&argsRaw, "args", "", "")
	})
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) != 1 {
		return fail(stderr, opts.pretty, 2, "bad_request", "invoke 需要且仅需要一个 <command> 参数")
	}
	command := strings.TrimSpace(pos[0])
	if command == "" {
		return fail(stderr, opts.pretty, 2, "bad_request", "command 不能为空")
	}
	argMap := map[string]any{}
	if flagWasSet(fs, "args") {
		raw, err := loadArgsValue(argsRaw, stdin)
		if err != nil {
			return fail(stderr, opts.pretty, 2, "bad_request", err.Error())
		}
		var parsed any
		if err := json.Unmarshal(bytes.TrimSpace(raw), &parsed); err != nil {
			return fail(stderr, opts.pretty, 2, "bad_request", "--args 不是合法 JSON")
		}
		m, ok := parsed.(map[string]any)
		if !ok {
			return fail(stderr, opts.pretty, 2, "bad_request", "--args 必须为 JSON 对象")
		}
		argMap = m
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	return c.invoke(stdout, stderr, opts.pretty, command, argMap)
}

func cmdRequest(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var jsonBody, dataBody string
	pos, fs, opts, err := parseClientCommand("request", args, func(fs *flag.FlagSet) {
		fs.StringVar(&jsonBody, "json", "", "")
		fs.StringVar(&dataBody, "data", "", "")
	})
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	jsonSet := flagWasSet(fs, "json")
	dataSet := flagWasSet(fs, "data")
	if jsonSet && dataSet {
		return fail(stderr, opts.pretty, 2, "bad_request", "--json 与 --data 只能二选一")
	}
	if len(pos) != 2 {
		return fail(stderr, opts.pretty, 2, "bad_request", "request 需要 <METHOD> <path>")
	}
	method := strings.ToUpper(strings.TrimSpace(pos[0]))
	path := strings.TrimSpace(pos[1])
	if method == "" {
		return fail(stderr, opts.pretty, 2, "bad_request", "METHOD 不能为空")
	}
	if !strings.HasPrefix(path, "/") {
		return fail(stderr, opts.pretty, 2, "bad_request", "path 必须以 / 开头")
	}
	var body []byte
	contentType := ""
	if jsonSet {
		raw, err := loadDataValue(jsonBody, stdin)
		if err != nil {
			return fail(stderr, opts.pretty, 2, "bad_request", err.Error())
		}
		if !json.Valid(raw) {
			return fail(stderr, opts.pretty, 2, "bad_request", "--json 不是合法 JSON")
		}
		body = raw
		contentType = "application/json"
	} else if dataSet {
		raw, err := loadDataValue(dataBody, stdin)
		if err != nil {
			return fail(stderr, opts.pretty, 2, "bad_request", err.Error())
		}
		body = raw
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	start := time.Now()
	res, err := c.doRequest(method, path, body, contentType, false)
	if err != nil {
		return transportFailure(stderr, opts.pretty, err)
	}
	result := map[string]any{
		"status":     res.StatusCode,
		"headers":    res.Header,
		"body":       string(res.Body),
		"bodyBase64": base64.StdEncoding.EncodeToString(res.Body),
		"durationMs": time.Since(start).Milliseconds(),
	}
	if json.Valid(res.Body) {
		var parsed any
		if json.Unmarshal(res.Body, &parsed) == nil {
			result["json"] = parsed
		}
	}
	writeJSONOut(stdout, opts.pretty, map[string]any{"ok": true, "result": result})
	return 0
}

func cmdInfo(args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand("info", args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "info 不接受位置参数")
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	statusResult, serr := callAndDecode(c, http.MethodGet, "/cli/v1/status", nil)
	if serr != nil {
		return fail(stderr, opts.pretty, serr.exit, serr.code, serr.message)
	}
	healthResult, serr := callAndDecode(c, http.MethodPost, "/cli/v1/invoke", map[string]any{
		"command": "health",
		"args":    map[string]any{},
	})
	if serr != nil {
		return fail(stderr, opts.pretty, serr.exit, serr.code, serr.message)
	}
	scenariosResult, serr := callAndDecode(c, http.MethodPost, "/cli/v1/invoke", map[string]any{
		"command": "scenarios",
		"args":    map[string]any{},
	})
	if serr != nil {
		return fail(stderr, opts.pretty, serr.exit, serr.code, serr.message)
	}
	items, _ := scenariosResult["scenarios"].([]any)
	categories := []string{}
	seen := map[string]bool{}
	ids := []string{}
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if cat, _ := m["category"].(string); cat != "" && !seen[cat] {
			seen[cat] = true
			categories = append(categories, cat)
		}
		if id, _ := m["id"].(string); id != "" {
			ids = append(ids, id)
		}
	}
	writeJSONOut(stdout, opts.pretty, map[string]any{
		"ok": true,
		"result": map[string]any{
			"endpoint": c.endpoint,
			"status":   statusResult,
			"health":   healthResult,
			"scenarios": map[string]any{
				"count":      len(items),
				"categories": categories,
				"ids":        ids,
			},
		},
	})
	return 0
}

func cmdDoctor(args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand("doctor", args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "doctor 不接受位置参数")
	}
	c, code := newClientOrFail(opts, stderr)
	if code != 0 {
		return code
	}
	healthRes, err := c.doRequest(http.MethodGet, "/api/v1/health", nil, "", false)
	if err != nil {
		return transportFailure(stderr, opts.pretty, err)
	}
	if healthRes.StatusCode != http.StatusOK {
		return fail(stderr, opts.pretty, 1, "health_failed", fmt.Sprintf("健康检查失败：HTTP %d", healthRes.StatusCode))
	}
	var health map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(healthRes.Body), &health); err != nil {
		return fail(stderr, opts.pretty, 1, "health_failed", "健康检查响应不是合法 JSON")
	}
	if ok, _ := health["ok"].(bool); !ok {
		return fail(stderr, opts.pretty, 1, "health_failed", "健康检查响应 ok 不为 true")
	}
	service, _ := health["service"].(string)
	if service == "" {
		return fail(stderr, opts.pretty, 1, "health_failed", "健康检查缺少 service 字段")
	}
	statusResult, serr := callAndDecode(c, http.MethodGet, "/cli/v1/status", nil)
	if serr != nil {
		return fail(stderr, opts.pretty, serr.exit, serr.code, serr.message)
	}
	healthVersion, _ := health["version"].(string)
	statusVersion, _ := statusResult["version"].(string)
	name, _ := statusResult["name"].(string)
	profile, _ := statusResult["profile"].(string)
	if statusVersion == "" || name == "" {
		return fail(stderr, opts.pretty, 1, "invalid_response", "CLI status 响应缺少 name/version")
	}
	if healthVersion != statusVersion {
		return fail(stderr, opts.pretty, 1, "version_mismatch",
			fmt.Sprintf("健康检查版本 %q 与 CLI status 版本 %q 不一致", healthVersion, statusVersion))
	}
	checks := []map[string]any{
		{"name": "discovery", "ok": true, "detail": service},
		{"name": "connectivity", "ok": true, "detail": c.endpoint},
		{"name": "auth", "ok": true, "detail": "cli status authorized"},
		{"name": "version", "ok": true, "detail": statusVersion},
	}
	writeJSONOut(stdout, opts.pretty, map[string]any{
		"ok": true,
		"result": map[string]any{
			"endpoint":   c.endpoint,
			"name":       name,
			"version":    statusVersion,
			"profile":    profile,
			"cliEnabled": statusResult["cliEnabled"],
			"commands":   statusResult["commands"],
			"health":     health,
			"checks":     checks,
		},
	})
	return 0
}

func cmdToken(args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand("token", args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "token 不接受位置参数")
	}
	tok, err := GenerateToken()
	if err != nil {
		return fail(stderr, opts.pretty, 1, "command_failed", "生成 token 失败: "+err.Error())
	}
	writeJSONOut(stdout, opts.pretty, map[string]any{"ok": true, "token": tok})
	return 0
}

func cmdHelp(args []string, stdout, stderr io.Writer) int {
	pos, _, opts, err := parseClientCommand("help", args, nil)
	if err != nil {
		return fail(stderr, false, 2, "bad_request", err.Error())
	}
	if len(pos) > 0 {
		return fail(stderr, opts.pretty, 2, "bad_request", "help 不接受位置参数")
	}
	writeJSONOut(stdout, opts.pretty, map[string]any{
		"ok":          true,
		"name":        "dingdong-mobile-range",
		"usage":       "range-server <subcommand> [flags]",
		"subcommands": knownSubcommands,
		"globalFlags": []string{
			"--endpoint/-e", "--token", "--token-file", "--pretty", "--timeout-ms",
			"--ca", "--insecure", "--client-cert", "--client-key",
		},
		"env": []string{
			"DINGDONG_CLI_ENDPOINT", "DINGDONG_CLI_TOKEN", "DINGDONG_CLI_TOKEN_FILE",
		},
		"examples": []string{
			"range-server status --endpoint http://127.0.0.1:18081",
			"range-server doctor --endpoint https://127.0.0.1:18443 --ca src/shared/certs/ca.crt",
			"range-server invoke scenarios --endpoint http://192.168.1.10:18081 --token <token>",
			"range-server records --limit 20",
			"range-server request GET /api/v1/health",
			"range-server token",
		},
	})
	return 0
}

func loadArgsValue(value string, stdin io.Reader) ([]byte, error) {
	if value == "-" {
		return readStdinLimited(stdin)
	}
	if strings.HasPrefix(value, "@") {
		path := strings.TrimPrefix(value, "@")
		if path == "" {
			return nil, fmt.Errorf("@ 后缺少文件路径")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 args 文件失败: %w", err)
		}
		return data, nil
	}
	return []byte(value), nil
}

func loadDataValue(value string, stdin io.Reader) ([]byte, error) {
	if strings.HasPrefix(value, "@") {
		path := strings.TrimPrefix(value, "@")
		if path == "" {
			return nil, fmt.Errorf("@ 后缺少文件路径")
		}
		if path == "-" {
			return readStdinLimited(stdin)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取数据文件失败: %w", err)
		}
		return data, nil
	}
	return []byte(value), nil
}

func readStdinLimited(stdin io.Reader) ([]byte, error) {
	if stdin == nil {
		return nil, fmt.Errorf("无法读取标准输入")
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxClientResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取标准输入失败: %w", err)
	}
	return data, nil
}
