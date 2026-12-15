package config_test

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"github.com/stretchr/testify/require"
)

func TestParseServerConfigAuditDefaults(t *testing.T) {
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")

	serverConfig := parseServerConfig(t, nil)

	require.Empty(t, serverConfig.AuditFile)
	require.Empty(t, serverConfig.AuditURL)
}

func TestParseServerConfigAuditFlags(t *testing.T) {
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")

	serverConfig := parseServerConfig(t, []string{
		"--audit-file", "audit.log",
		"--audit-url", "http://audit.example/events",
	})

	require.Equal(t, "audit.log", serverConfig.AuditFile)
	require.Equal(t, "http://audit.example/events", serverConfig.AuditURL)
}

func TestParseServerConfigAuditEnvironmentOverridesFlags(t *testing.T) {
	t.Setenv("AUDIT_FILE", "env-audit.log")
	t.Setenv("AUDIT_URL", "http://env-audit.example/events")

	serverConfig := parseServerConfig(t, []string{
		"--audit-file", "flag-audit.log",
		"--audit-url", "http://flag-audit.example/events",
	})

	require.Equal(t, "env-audit.log", serverConfig.AuditFile)
	require.Equal(t, "http://env-audit.example/events", serverConfig.AuditURL)
}

func TestParseServerConfigPprofEnvironment(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  bool
	}{
		{name: "default", want: false},
		{name: "disabled", value: "false", set: true, want: false},
		{name: "enabled", value: "true", set: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("PPROF_ENABLED", tt.value)
			} else {
				t.Setenv("PPROF_ENABLED", "")
				require.NoError(t, os.Unsetenv("PPROF_ENABLED"))
			}

			serverConfig := parseServerConfig(t, nil)

			require.Equal(t, tt.want, serverConfig.PprofEnabled)
		})
	}
}

func TestParseServerConfigPprofAddress(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
		set   bool
	}{
		{name: "default", want: ":6060"},
		{name: "environment override", value: "0.0.0.0:6061", set: true, want: "0.0.0.0:6061"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("PPROF_ADDRESS", tt.value)
			} else {
				t.Setenv("PPROF_ADDRESS", "")
				require.NoError(t, os.Unsetenv("PPROF_ADDRESS"))
			}

			serverConfig := parseServerConfig(t, nil)

			require.Equal(t, tt.want, serverConfig.PprofAddress)
		})
	}
}

func TestParseServerConfigInvalidPprofEnvironment(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "invalid")

	_, err := parseServerConfigWithError(t, nil)

	require.Error(t, err)
}

func TestParseServerConfigCryptoKey(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want string
		args []string
	}{
		{name: "default", want: ""},
		{name: "flag", args: []string{"--crypto-key", "flag-private.pem"}, want: "flag-private.pem"},
		{name: "environment overrides flag", args: []string{"--crypto-key", "flag-private.pem"}, env: "env-private.pem", want: "env-private.pem"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CRYPTO_KEY", test.env)
			serverConfig := parseServerConfig(t, test.args)
			require.Equal(t, test.want, serverConfig.CryptoKey)
		})
	}
}

func TestParseServerConfigFromJSON(t *testing.T) {
	content := `{
		"address": "file:8080",
		"grpc_address": "file:9090",
		"restore": false,
		"store_interval": "1s",
		"store_file": "file.json",
		"database_dsn": "file-dsn",
		"key": "file-key",
		"crypto_key": "file-private.pem",
		"trusted_subnet": "192.168.1.0/24",
		"audit_file": "file-audit.log",
		"audit_url": "http://file-audit.example/events",
		"pprof_address": "127.0.0.1:6062",
		"pprof_enabled": true,
		"grpc_tls_cert": "file-cert.pem",
		"grpc_tls_key": "file-key.pem"
	}`
	want := &config.Server{
		Address:       "file:8080",
		GRPCAddress:   "file:9090",
		FilePath:      "file.json",
		DatabaseDSN:   "file-dsn",
		Key:           "file-key",
		CryptoKey:     "file-private.pem",
		TrustedSubnet: "192.168.1.0/24",
		AuditFile:     "file-audit.log",
		AuditURL:      "http://file-audit.example/events",
		PprofAddress:  "127.0.0.1:6062",
		GRPCTLSCert:   "file-cert.pem",
		GRPCTLSKey:    "file-key.pem",
		StoreInterval: 1,
		Restore:       false,
		PprofEnabled:  true,
	}

	for _, flagName := range []string{"-c", "-config"} {
		t.Run(flagName, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, content)

			serverConfig, err := parseServerConfigWithError(t, []string{flagName, filePath})

			require.NoError(t, err)
			require.Equal(t, want, serverConfig)
		})
	}
}

func TestParseServerConfigPriority(t *testing.T) {
	tests := []struct {
		wantDefault any
		wantFile    any
		wantFlag    any
		wantEnv     any
		read        func(*config.Server) any
		name        string
		json        string
		envName     string
		envValue    string
		flagArgs    []string
	}{
		{
			name: "address", json: `{"address":"file:8080"}`, flagArgs: []string{"-a", "flag:8080"},
			envName: "ADDRESS", envValue: "env:8080", wantDefault: "localhost:8080", wantFile: "file:8080",
			wantFlag: "flag:8080", wantEnv: "env:8080", read: func(c *config.Server) any { return c.Address },
		},
		{
			name: "gRPC address", json: `{"grpc_address":"file:9090"}`, flagArgs: []string{"-g", "flag:9090"},
			envName: "GRPC_ADDRESS", envValue: "env:9090", wantDefault: "", wantFile: "file:9090",
			wantFlag: "flag:9090", wantEnv: "env:9090", read: func(c *config.Server) any { return c.GRPCAddress },
		},
		{
			name: "gRPC address alias", json: `{"grpc_address":"file:9090"}`, flagArgs: []string{"-grpc-address", "flag:9090"},
			envName: "GRPC_ADDRESS", envValue: "env:9090", wantDefault: "", wantFile: "file:9090",
			wantFlag: "flag:9090", wantEnv: "env:9090", read: func(c *config.Server) any { return c.GRPCAddress },
		},
		{
			name: "restore", json: `{"restore":false}`, flagArgs: []string{"-r=true"},
			envName: "RESTORE", envValue: "false", wantDefault: true, wantFile: false,
			wantFlag: true, wantEnv: false, read: func(c *config.Server) any { return c.Restore },
		},
		{
			name: "store interval", json: `{"store_interval":"30s"}`, flagArgs: []string{"-i", "40"},
			envName: "STORE_INTERVAL", envValue: "50", wantDefault: 300, wantFile: 30,
			wantFlag: 40, wantEnv: 50, read: func(c *config.Server) any { return c.StoreInterval },
		},
		{
			name: "store file", json: `{"store_file":"file.json"}`, flagArgs: []string{"-f", "flag.json"},
			envName: "FILE_STORAGE_PATH", envValue: "env.json", wantDefault: "db.json", wantFile: "file.json",
			wantFlag: "flag.json", wantEnv: "env.json", read: func(c *config.Server) any { return c.FilePath },
		},
		{
			name: "database DSN", json: `{"database_dsn":"file-dsn"}`, flagArgs: []string{"-d", "flag-dsn"},
			envName: "DATABASE_DSN", envValue: "env-dsn", wantDefault: "", wantFile: "file-dsn",
			wantFlag: "flag-dsn", wantEnv: "env-dsn", read: func(c *config.Server) any { return c.DatabaseDSN },
		},
		{
			name: "key", json: `{"key":"file-key"}`, flagArgs: []string{"-k", "flag-key"},
			envName: "KEY", envValue: "env-key", wantDefault: "", wantFile: "file-key",
			wantFlag: "flag-key", wantEnv: "env-key", read: func(c *config.Server) any { return c.Key },
		},
		{
			name: "crypto key", json: `{"crypto_key":"file.pem"}`, flagArgs: []string{"-crypto-key", "flag.pem"},
			envName: "CRYPTO_KEY", envValue: "env.pem", wantDefault: "", wantFile: "file.pem",
			wantFlag: "flag.pem", wantEnv: "env.pem", read: func(c *config.Server) any { return c.CryptoKey },
		},
		{
			name: "gRPC TLS certificate", json: `{"grpc_tls_cert":"file-cert.pem"}`, flagArgs: []string{"-grpc-tls-cert", "flag-cert.pem"},
			envName: "GRPC_TLS_CERT", envValue: "env-cert.pem", wantDefault: "", wantFile: "file-cert.pem",
			wantFlag: "flag-cert.pem", wantEnv: "env-cert.pem", read: func(c *config.Server) any { return c.GRPCTLSCert },
		},
		{
			name: "gRPC TLS key", json: `{"grpc_tls_key":"file-key.pem"}`, flagArgs: []string{"-grpc-tls-key", "flag-key.pem"},
			envName: "GRPC_TLS_KEY", envValue: "env-key.pem", wantDefault: "", wantFile: "file-key.pem",
			wantFlag: "flag-key.pem", wantEnv: "env-key.pem", read: func(c *config.Server) any { return c.GRPCTLSKey },
		},
		{
			name: "trusted subnet", json: `{"trusted_subnet":"192.168.1.0/24, 10.0.0.0/8"}`,
			flagArgs: []string{"-t", "2001:db8::/32"}, envName: "TRUSTED_SUBNET",
			envValue: "203.0.113.0/24,198.51.100.0/24", wantDefault: "",
			wantFile: "192.168.1.0/24, 10.0.0.0/8", wantFlag: "2001:db8::/32",
			wantEnv: "203.0.113.0/24,198.51.100.0/24", read: func(c *config.Server) any { return c.TrustedSubnet },
		},
		{
			name: "audit file", json: `{"audit_file":"file.log"}`, flagArgs: []string{"-audit-file", "flag.log"},
			envName: "AUDIT_FILE", envValue: "env.log", wantDefault: "", wantFile: "file.log",
			wantFlag: "flag.log", wantEnv: "env.log", read: func(c *config.Server) any { return c.AuditFile },
		},
		{
			name: "audit URL", json: `{"audit_url":"http://file.example"}`, flagArgs: []string{"-audit-url", "http://flag.example"},
			envName: "AUDIT_URL", envValue: "http://env.example", wantDefault: "", wantFile: "http://file.example",
			wantFlag: "http://flag.example", wantEnv: "http://env.example", read: func(c *config.Server) any { return c.AuditURL },
		},
		{
			name: "pprof address", json: `{"pprof_address":"127.0.0.1:6062"}`,
			envName: "PPROF_ADDRESS", envValue: "127.0.0.1:6063", wantDefault: ":6060", wantFile: "127.0.0.1:6062",
			wantEnv: "127.0.0.1:6063", read: func(c *config.Server) any { return c.PprofAddress },
		},
		{
			name: "pprof enabled", json: `{"pprof_enabled":true}`,
			envName: "PPROF_ENABLED", envValue: "false", wantDefault: false, wantFile: true,
			wantEnv: false, read: func(c *config.Server) any { return c.PprofEnabled },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, test.json)

			t.Run("default", func(t *testing.T) {
				serverConfig := parseServerConfig(t, nil)
				require.Equal(t, test.wantDefault, test.read(serverConfig))
			})

			t.Run("file", func(t *testing.T) {
				serverConfig := parseServerConfig(t, []string{"-config", filePath})
				require.Equal(t, test.wantFile, test.read(serverConfig))
			})

			if len(test.flagArgs) > 0 {
				t.Run("flag overrides file", func(t *testing.T) {
					args := append([]string{"-config", filePath}, test.flagArgs...)
					serverConfig := parseServerConfig(t, args)
					require.Equal(t, test.wantFlag, test.read(serverConfig))
				})
			}

			t.Run("environment overrides flag and file", func(t *testing.T) {
				t.Setenv(test.envName, test.envValue)
				args := append([]string{"-config", filePath}, test.flagArgs...)
				serverConfig := parseServerConfig(t, args)
				require.Equal(t, test.wantEnv, test.read(serverConfig))
			})
		})
	}
}

func TestParseServerConfigStoreFileEnvironmentAliases(t *testing.T) {
	tests := []struct {
		name    string
		primary string
		legacy  string
		want    string
	}{
		{name: "primary", primary: "primary.json", want: "primary.json"},
		{name: "legacy", legacy: "legacy.json", want: "legacy.json"},
		{name: "primary overrides legacy", primary: "primary.json", legacy: "legacy.json", want: "primary.json"},
		{name: "empty primary uses legacy", primary: "", legacy: "legacy.json", want: "legacy.json"},
		{name: "empty variables preserve flag and JSON priority", want: "flag.json"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, `{"store_file":"file.json"}`)
			t.Setenv("STORE_FILE", test.primary)
			t.Setenv("FILE_STORAGE_PATH", test.legacy)

			serverConfig := parseServerConfig(t, []string{"-config", filePath, "-f", "flag.json"})

			require.Equal(t, test.want, serverConfig.FilePath)
		})
	}
}

func TestParseServerConfigExplicitValuesOverrideJSON(t *testing.T) {
	tests := []struct {
		want     any
		read     func(*config.Server) any
		name     string
		json     string
		flagArgs []string
	}{
		{
			name: "default address", json: `{"address":"file:8080"}`, flagArgs: []string{"-a", "localhost:8080"},
			want: "localhost:8080", read: func(c *config.Server) any { return c.Address },
		},
		{
			name: "false restore", json: `{"restore":true}`, flagArgs: []string{"-r=false"},
			want: false, read: func(c *config.Server) any { return c.Restore },
		},
		{
			name: "zero store interval", json: `{"store_interval":"30s"}`, flagArgs: []string{"-i", "0"},
			want: 0, read: func(c *config.Server) any { return c.StoreInterval },
		},
		{
			name: "empty key", json: `{"key":"file-key"}`, flagArgs: []string{"-k", ""},
			want: "", read: func(c *config.Server) any { return c.Key },
		},
		{
			name: "empty trusted subnet", json: `{"trusted_subnet":"192.168.1.0/24"}`,
			flagArgs: []string{"-t", ""}, want: "", read: func(c *config.Server) any { return c.TrustedSubnet },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, test.json)
			args := append([]string{"-config", filePath}, test.flagArgs...)

			serverConfig := parseServerConfig(t, args)

			require.Equal(t, test.want, test.read(serverConfig))
		})
	}
}

func TestParseServerConfigWithoutJSONAndEmptyJSON(t *testing.T) {
	want := &config.Server{
		Address:       "localhost:8080",
		FilePath:      "db.json",
		PprofAddress:  ":6060",
		StoreInterval: 300,
		Restore:       true,
	}

	emptyJSON := "{}"
	for _, test := range []struct {
		json *string
		name string
	}{
		{name: "without JSON"},
		{name: "empty JSON", json: &emptyJSON},
	} {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			var args []string
			if test.json != nil {
				args = []string{"-config", writeServerConfigFile(t, *test.json)}
			}

			serverConfig := parseServerConfig(t, args)

			require.Equal(t, want, serverConfig)
		})
	}
}

func TestParseServerConfigJSONZeroValues(t *testing.T) {
	resetServerEnvironment(t)
	filePath := writeServerConfigFile(t, `{
		"restore": false,
		"store_interval": "0s",
		"store_file": "",
		"pprof_address": "",
		"pprof_enabled": false
	}`)

	serverConfig := parseServerConfig(t, []string{"-config", filePath})

	require.False(t, serverConfig.Restore)
	require.Zero(t, serverConfig.StoreInterval)
	require.Empty(t, serverConfig.FilePath)
	require.Empty(t, serverConfig.PprofAddress)
	require.False(t, serverConfig.PprofEnabled)
}

func TestParseServerConfigEnvironmentSelectsFile(t *testing.T) {
	resetServerEnvironment(t)
	flagPath := writeServerConfigFile(t, `{"address":"flag-path:8080"}`)
	envPath := writeServerConfigFile(t, `{"address":"env-path:8080"}`)
	t.Setenv("CONFIG", envPath)

	serverConfig := parseServerConfig(t, []string{"-config", flagPath})

	require.Equal(t, "env-path:8080", serverConfig.Address)
}

func TestParseServerConfigJSONErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "malformed file", content: `{"address":`, want: []string{"decode config file"}},
		{name: "unknown field", content: `{"unknown":true}`, want: []string{"unknown field"}},
		{name: "numeric store interval", content: `{"store_interval":30}`, want: []string{"cannot unmarshal number"}},
		{name: "invalid store interval", content: `{"store_interval":"invalid"}`, want: []string{"store_interval", "parse duration"}},
		{name: "fractional store interval", content: `{"store_interval":"1500ms"}`, want: []string{"store_interval", "whole number of seconds"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, test.content)

			_, err := parseServerConfigWithError(t, []string{"-config", filePath})

			require.Error(t, err)
			require.ErrorContains(t, err, filePath)
			for _, want := range test.want {
				require.ErrorContains(t, err, want)
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		resetServerEnvironment(t)
		filePath := filepath.Join(t.TempDir(), "missing.json")

		_, err := parseServerConfigWithError(t, []string{"-config", filePath})

		require.Error(t, err)
		require.ErrorContains(t, err, filePath)
	})
}

func TestParseServerConfigFlagPosition(t *testing.T) {
	tests := []struct {
		buildArgs func(string) []string
		name      string
	}{
		{
			name: "config between other flags",
			buildArgs: func(path string) []string {
				return []string{"-k", "flag-key", "-config", path, "-i", "40"}
			},
		},
		{
			name: "config last",
			buildArgs: func(path string) []string {
				return []string{"-k", "flag-key", "-i", "40", "-c", path}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetServerEnvironment(t)
			filePath := writeServerConfigFile(t, `{"address":"file:8080","store_interval":"30s","restore":true}`)

			serverConfig := parseServerConfig(t, test.buildArgs(filePath))

			require.Equal(t, "file:8080", serverConfig.Address)
			require.Equal(t, 40, serverConfig.StoreInterval)
			require.True(t, serverConfig.Restore)
			require.Equal(t, "flag-key", serverConfig.Key)
		})
	}
}

func resetServerEnvironment(t *testing.T) {
	t.Helper()

	for _, name := range []string{
		"CONFIG", "ADDRESS", "RESTORE", "STORE_INTERVAL", "STORE_FILE", "FILE_STORAGE_PATH", "DATABASE_DSN", "KEY",
		"CRYPTO_KEY", "TRUSTED_SUBNET", "AUDIT_FILE", "AUDIT_URL", "PPROF_ADDRESS", "PPROF_ENABLED",
		"GRPC_ADDRESS", "GRPC_TLS_CERT", "GRPC_TLS_KEY",
	} {
		t.Setenv(name, "")
	}
}

func writeServerConfigFile(t *testing.T, content string) string {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), "server.json")
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))

	return filePath
}

func parseServerConfig(t *testing.T, args []string) *config.Server {
	t.Helper()

	serverConfig, err := parseServerConfigWithError(t, args)
	require.NoError(t, err)

	return serverConfig
}

func parseServerConfigWithError(t *testing.T, args []string) (*config.Server, error) {
	t.Helper()

	originalCommandLine := flag.CommandLine
	originalArgs := os.Args
	flag.CommandLine = flag.NewFlagSet("server", flag.ContinueOnError)
	flag.CommandLine.SetOutput(io.Discard)
	os.Args = append([]string{"server"}, args...)
	t.Cleanup(func() {
		flag.CommandLine = originalCommandLine
		os.Args = originalArgs
	})

	return config.ParseServerConfig()
}
