package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"dingdong-mobile-range/server/internal/buildinfo"
	"gopkg.in/yaml.v3"
)

const (
	// MinTokenLength is the minimal accepted remote token length after trimming spaces.
	MinTokenLength = 16
)

// FileConfig mirrors the camelCase YAML configuration file.
type FileConfig struct {
	Version       int    `yaml:"version"`
	Enabled       *bool  `yaml:"enabled"`
	RemoteEnabled *bool  `yaml:"remoteEnabled"`
	RemoteToken   string `yaml:"remoteToken"`
}

// Config is the resolved effective CLI control-plane configuration.
type Config struct {
	Enabled       bool
	RemoteEnabled bool
	RemoteToken   string
	Profile       string
	ConfigPath    string
}

// Options carries command-line inputs plus injectable environment for resolution.
type Options struct {
	CLIMode    string
	ConfigPath string
	Token      string
	TokenFile  string
	Remote     *bool
	Getenv     func(string) string
}

// DefaultProfile returns the current build profile.
func DefaultProfile() string {
	return buildinfo.Profile()
}

// ResolveConfigPath applies flag > env > default config path precedence.
func ResolveConfigPath(flagPath string, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if p := strings.TrimSpace(flagPath); p != "" {
		return p
	}
	if p := strings.TrimSpace(getenv("DINGDONG_CLI_CONFIG")); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, "dingdong", "mobile-range", "cli.yaml")
}

// Resolve computes effective CLI configuration:
// command flags > environment variables > config file > build default.
func Resolve(opts Options) (Config, error) {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	cfg := Config{
		Enabled:       !buildinfo.IsProd(),
		RemoteEnabled: false,
		Profile:       buildinfo.Profile(),
	}
	cfgPath := ResolveConfigPath(opts.ConfigPath, getenv)
	cfg.ConfigPath = cfgPath
	fc, err := readFileConfig(cfgPath)
	if err != nil {
		return Config{}, err
	}
	if fc.Enabled != nil {
		cfg.Enabled = *fc.Enabled
	}
	if fc.RemoteEnabled != nil {
		cfg.RemoteEnabled = *fc.RemoteEnabled
	}
	token := strings.TrimSpace(fc.RemoteToken)

	if v := strings.TrimSpace(getenv("DINGDONG_CLI")); v != "" {
		b, err := parseOnOff(v)
		if err != nil {
			return Config{}, fmt.Errorf("环境变量 DINGDONG_CLI %w", err)
		}
		cfg.Enabled = b
	}
	if v := strings.TrimSpace(getenv("DINGDONG_CLI_REMOTE")); v != "" {
		b, err := parseRemoteBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("环境变量 DINGDONG_CLI_REMOTE %w", err)
		}
		cfg.RemoteEnabled = b
	}
	if v := strings.TrimSpace(getenv("DINGDONG_CLI_TOKEN")); v != "" {
		token = v
	}

	if mode := strings.TrimSpace(opts.CLIMode); mode != "" {
		switch strings.ToLower(mode) {
		case "auto":
			cfg.Enabled = !buildinfo.IsProd()
		case "on":
			cfg.Enabled = true
		case "off":
			cfg.Enabled = false
		default:
			return Config{}, fmt.Errorf("无效的 -cli 取值 %q（仅支持 auto|on|off）", opts.CLIMode)
		}
	}
	if opts.Remote != nil {
		cfg.RemoteEnabled = *opts.Remote
	}
	if tok := strings.TrimSpace(opts.Token); tok != "" {
		token = tok
	} else if opts.TokenFile != "" {
		data, err := os.ReadFile(opts.TokenFile)
		if err != nil {
			return Config{}, fmt.Errorf("读取 -cli-token-file 失败: %w", err)
		}
		token = strings.TrimSpace(string(data))
	}

	if opts.Remote != nil && *opts.Remote && !ValidToken(token) {
		return Config{}, fmt.Errorf("显式指定 -cli-remote 需要有效 token（去空白后至少 %d 个字符）", MinTokenLength)
	}
	if cfg.RemoteEnabled {
		token = NormalizeToken(token)
		if len(token) < MinTokenLength {
			return Config{}, fmt.Errorf("远程访问已启用但 token 无效：去空白后长度必须 ≥ %d（当前 %d）", MinTokenLength, len(token))
		}
		cfg.RemoteToken = token
	} else {
		cfg.RemoteToken = ""
	}
	return cfg, nil
}

func readFileConfig(path string) (FileConfig, error) {
	if strings.TrimSpace(path) == "" {
		return FileConfig{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return FileConfig{}, nil
		}
		return FileConfig{}, fmt.Errorf("读取 CLI 配置文件 %s 失败: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return FileConfig{}, nil
	}
	var fc FileConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&fc); err != nil && !errors.Is(err, io.EOF) {
		return FileConfig{}, fmt.Errorf("解析 CLI 配置文件 %s 失败: %w", path, err)
	}
	if fc.Version != 0 && fc.Version != 1 {
		return FileConfig{}, fmt.Errorf("CLI 配置文件 %s 版本不受支持: %d", path, fc.Version)
	}
	return fc, nil
}

func parseOnOff(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on":
		return true, nil
	case "0", "false", "off":
		return false, nil
	default:
		return false, fmt.Errorf("取值无效 %q（支持 1/0/true/false/on/off）", v)
	}
}

func parseRemoteBool(v string) (bool, error) {
	switch strings.TrimSpace(v) {
	case "1":
		return true, nil
	case "0":
		return false, nil
	default:
		return false, fmt.Errorf("取值无效 %q（支持 1/0）", v)
	}
}
