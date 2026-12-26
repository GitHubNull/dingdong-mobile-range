package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dingdong-mobile-range/server/internal/buildinfo"
)

func setBuildMode(t *testing.T, mode string) {
	t.Helper()
	old := buildinfo.Mode
	buildinfo.Mode = mode
	t.Cleanup(func() { buildinfo.Mode = old })
}

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cli.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return p
}

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func missingPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "does-not-exist.yaml")
}

func TestResolveBuildDefaults(t *testing.T) {
	setBuildMode(t, "dev")
	cfg, err := Resolve(Options{ConfigPath: missingPath(t), Getenv: envMap(nil)})
	if err != nil {
		t.Fatalf("dev resolve: %v", err)
	}
	if !cfg.Enabled || cfg.RemoteEnabled || cfg.RemoteToken != "" || cfg.Profile != "dev" {
		t.Fatalf("unexpected dev defaults: %+v", cfg)
	}

	setBuildMode(t, "prod")
	cfg, err = Resolve(Options{ConfigPath: missingPath(t), Getenv: envMap(nil)})
	if err != nil {
		t.Fatalf("prod resolve: %v", err)
	}
	if cfg.Enabled || cfg.Profile != "prod" {
		t.Fatalf("unexpected prod defaults: %+v", cfg)
	}
}

func TestResolveConfigFileFields(t *testing.T) {
	setBuildMode(t, "dev")
	p := writeConfigFile(t, `version: 1
enabled: false
remoteEnabled: true
remoteToken: "config-token-1234567890"
`)
	cfg, err := Resolve(Options{ConfigPath: p, Getenv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || !cfg.RemoteEnabled || cfg.RemoteToken != "config-token-1234567890" {
		t.Fatalf("config file fields not applied: %+v", cfg)
	}
	if cfg.ConfigPath != p {
		t.Fatalf("config path = %q, want %q", cfg.ConfigPath, p)
	}

	// Omitted enabled keeps build default.
	p2 := writeConfigFile(t, "version: 1\nremoteEnabled: false\n")
	cfg, err = Resolve(Options{ConfigPath: p2, Getenv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.RemoteEnabled {
		t.Fatalf("omitted enabled should keep dev default: %+v", cfg)
	}
}

func TestResolvePrecedenceFlagEnvFile(t *testing.T) {
	setBuildMode(t, "dev")
	p := writeConfigFile(t, `version: 1
enabled: false
remoteEnabled: true
remoteToken: "config-token-1234567890"
`)
	remoteTrue := true
	// flags override env and file.
	cfg, err := Resolve(Options{
		CLIMode:    "on",
		ConfigPath: p,
		Token:      "flag-token-1234567890",
		Remote:     &remoteTrue,
		Getenv: envMap(map[string]string{
			"DINGDONG_CLI":        "off",
			"DINGDONG_CLI_REMOTE": "0",
			"DINGDONG_CLI_TOKEN":  "env-token-1234567890",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || !cfg.RemoteEnabled || cfg.RemoteToken != "flag-token-1234567890" {
		t.Fatalf("flag precedence failed: %+v", cfg)
	}

	// env overrides file.
	cfg, err = Resolve(Options{
		ConfigPath: p,
		Getenv: envMap(map[string]string{
			"DINGDONG_CLI":        "on",
			"DINGDONG_CLI_REMOTE": "1",
			"DINGDONG_CLI_TOKEN":  "env-token-1234567890",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || !cfg.RemoteEnabled || cfg.RemoteToken != "env-token-1234567890" {
		t.Fatalf("env precedence failed: %+v", cfg)
	}

	// -cli auto resets to build default and beats env/config.
	cfg, err = Resolve(Options{
		CLIMode:    "auto",
		ConfigPath: p,
		Getenv: envMap(map[string]string{
			"DINGDONG_CLI":        "on",
			"DINGDONG_CLI_REMOTE": "0",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled {
		t.Fatalf("dev auto should be enabled: %+v", cfg)
	}
	if cfg.RemoteEnabled || cfg.RemoteToken != "" {
		t.Fatalf("env remote=0 should clear remote token: %+v", cfg)
	}

	setBuildMode(t, "prod")
	cfg, err = Resolve(Options{
		CLIMode:    "auto",
		ConfigPath: p,
		Getenv: envMap(map[string]string{
			"DINGDONG_CLI": "on",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled {
		t.Fatalf("prod auto should be disabled even with DINGDONG_CLI=on overridden by -cli auto: %+v", cfg)
	}
}

func TestResolveConfigPathPrecedence(t *testing.T) {
	setBuildMode(t, "dev")
	flagCfg := writeConfigFile(t, "version: 1\nenabled: false\n")
	envCfg := writeConfigFile(t, "version: 1\nenabled: true\n")
	env := map[string]string{"DINGDONG_CLI_CONFIG": envCfg}

	cfg, err := Resolve(Options{ConfigPath: flagCfg, Getenv: envMap(env)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || cfg.ConfigPath != flagCfg {
		t.Fatalf("flag config path should win: %+v", cfg)
	}
	cfg, err = Resolve(Options{Getenv: envMap(env)})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.ConfigPath != envCfg {
		t.Fatalf("env config path should win: %+v", cfg)
	}

	// Default path under os.UserConfigDir()/dingdong/mobile-range/cli.yaml.
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	defaultPath := filepath.Join(xdg, "dingdong", "mobile-range", "cli.yaml")
	if err := os.MkdirAll(filepath.Dir(defaultPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(defaultPath, []byte("version: 1\nenabled: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Resolve(Options{Getenv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigPath != defaultPath || cfg.Enabled {
		t.Fatalf("default config path not used: %+v", cfg)
	}
}

func TestResolveRemoteTokenValidation(t *testing.T) {
	setBuildMode(t, "dev")
	cases := []struct {
		name    string
		opts    Options
		wantErr bool
	}{
		{
			name:    "remote enabled short token from file",
			opts:    Options{ConfigPath: writeConfigFile(t, "version: 1\nremoteEnabled: true\nremoteToken: \"short\"\n")},
			wantErr: true,
		},
		{
			name:    "trimmed token 15 chars rejected",
			opts:    Options{ConfigPath: missingPath(t), Remote: boolPtr(true), Token: " 1234567890abcde "},
			wantErr: true,
		},
		{
			name: "trimmed token 16 chars accepted",
			opts: Options{ConfigPath: missingPath(t), Remote: boolPtr(true), Token: " 1234567890abcdef "},
		},
		{
			name:    "explicit remote flag without token",
			opts:    Options{ConfigPath: missingPath(t), Remote: boolPtr(true)},
			wantErr: true,
		},
		{
			name: "remote disabled ignores short token",
			opts: Options{ConfigPath: writeConfigFile(t, "version: 1\nremoteEnabled: false\nremoteToken: \"short\"\n")},
		},
		{
			name: "explicit remote false disables file remote",
			opts: Options{ConfigPath: writeConfigFile(t, "version: 1\nremoteEnabled: true\nremoteToken: \"short\"\n"), Remote: boolPtr(false)},
		},
		{
			name:    "env remote 1 without token",
			opts:    Options{ConfigPath: missingPath(t), Getenv: envMap(map[string]string{"DINGDONG_CLI_REMOTE": "1"})},
			wantErr: true,
		},
		{
			name: "env remote 1 with valid token",
			opts: Options{ConfigPath: missingPath(t), Getenv: envMap(map[string]string{
				"DINGDONG_CLI_REMOTE": "1",
				"DINGDONG_CLI_TOKEN":  "env-token-1234567890",
			})},
		},
		{
			name: "token file overrides env",
			opts: Options{
				ConfigPath: missingPath(t),
				Remote:     boolPtr(true),
				TokenFile:  writeTokenFile(t, "file-token-1234567890\n"),
				Getenv: envMap(map[string]string{
					"DINGDONG_CLI_TOKEN": "env-token-1234567890",
				}),
			},
		},
		{
			name:    "invalid cli flag value",
			opts:    Options{ConfigPath: missingPath(t), CLIMode: "enable"},
			wantErr: true,
		},
		{
			name:    "invalid cli env value",
			opts:    Options{ConfigPath: missingPath(t), Getenv: envMap(map[string]string{"DINGDONG_CLI": "maybe"})},
			wantErr: true,
		},
		{
			name:    "invalid remote env value",
			opts:    Options{ConfigPath: missingPath(t), Getenv: envMap(map[string]string{"DINGDONG_CLI_REMOTE": "2"})},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.opts.Getenv == nil {
				tc.opts.Getenv = envMap(nil)
			}
			cfg, err := Resolve(tc.opts)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", cfg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !cfg.RemoteEnabled && cfg.RemoteToken != "" {
				t.Fatalf("remote disabled must ignore token: %+v", cfg)
			}
			if cfg.RemoteEnabled && len(cfg.RemoteToken) < MinTokenLength {
				t.Fatalf("enabled remote token too short: %+v", cfg)
			}
		})
	}
}

func TestResolveMalformedConfigAndTokenFile(t *testing.T) {
	setBuildMode(t, "dev")
	p := writeConfigFile(t, "version: [\n")
	if _, err := Resolve(Options{ConfigPath: p, Getenv: envMap(nil)}); err == nil {
		t.Fatal("malformed yaml should error")
	}
	if _, err := Resolve(Options{
		ConfigPath: missingPath(t),
		Remote:     boolPtr(true),
		TokenFile:  filepath.Join(t.TempDir(), "missing-token"),
		Getenv:     envMap(nil),
	}); err == nil {
		t.Fatal("missing token file should error")
	}
	if _, err := Resolve(Options{
		ConfigPath: writeConfigFile(t, "version: 2\nenabled: true\n"),
		Getenv:     envMap(nil),
	}); err == nil {
		t.Fatal("unsupported config version should error")
	}
}

func TestResolveTokenTrimmedFromConfig(t *testing.T) {
	setBuildMode(t, "dev")
	p := writeConfigFile(t, "version: 1\nremoteEnabled: true\nremoteToken: \"  1234567890abcdef  \"\n")
	cfg, err := Resolve(Options{ConfigPath: p, Getenv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RemoteToken != "1234567890abcdef" || strings.Contains(cfg.RemoteToken, " ") {
		t.Fatalf("token should be trimmed: %q", cfg.RemoteToken)
	}
}

func boolPtr(v bool) *bool { return &v }

func writeTokenFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "token.txt")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
