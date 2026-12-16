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

func TestParseAgentConfigCryptoKey(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want string
		args []string
	}{
		{name: "default", want: ""},
		{name: "flag", args: []string{"--crypto-key", "flag-public.pem"}, want: "flag-public.pem"},
		{name: "environment overrides flag", args: []string{"--crypto-key", "flag-public.pem"}, env: "env-public.pem", want: "env-public.pem"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CRYPTO_KEY", test.env)
			agentConfig, err := parseAgentConfigWithError(test.args)
			require.NoError(t, err)
			require.Equal(t, test.want, agentConfig.CryptoKey)
		})
	}
}

func TestParseAgentConfigFromJSON(t *testing.T) {
	content := `{
		"address": "file:8080",
		"grpc_address": "file:9090",
		"report_interval": "1s",
		"poll_interval": "1s",
		"key": "file-key",
		"crypto_key": "file-public.pem",
		"grpc_tls_ca": "file-ca.pem",
		"rate_limit": 3
	}`
	want := &config.Agent{
		Address:        "file:8080",
		GRPCAddress:    "file:9090",
		ReportInterval: 1,
		PoolInterval:   1,
		Key:            "file-key",
		CryptoKey:      "file-public.pem",
		GRPCTLSCA:      "file-ca.pem",
		RateLimit:      3,
	}

	for _, flagName := range []string{"-c", "-config"} {
		t.Run(flagName, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, content)

			agentConfig, err := parseAgentConfigWithError([]string{flagName, filePath})

			require.NoError(t, err)
			require.Equal(t, want, agentConfig)
		})
	}
}

func TestParseAgentConfigPriority(t *testing.T) {
	tests := []struct {
		wantDefault any
		wantFile    any
		wantFlag    any
		wantEnv     any
		read        func(*config.Agent) any
		name        string
		json        string
		envName     string
		envValue    string
		flagArgs    []string
	}{
		{
			name: "address", json: `{"address":"file:8080"}`, flagArgs: []string{"-a", "flag:8080"},
			envName: "ADDRESS", envValue: "env:8080", wantDefault: "localhost:8080", wantFile: "file:8080",
			wantFlag: "flag:8080", wantEnv: "env:8080", read: func(c *config.Agent) any { return c.Address },
		},
		{
			name: "gRPC address", json: `{"grpc_address":"file:9090"}`, flagArgs: []string{"-g", "flag:9090"},
			envName: "GRPC_ADDRESS", envValue: "env:9090", wantDefault: "", wantFile: "file:9090",
			wantFlag: "flag:9090", wantEnv: "env:9090", read: func(c *config.Agent) any { return c.GRPCAddress },
		},
		{
			name: "gRPC address alias", json: `{"grpc_address":"file:9090"}`, flagArgs: []string{"-grpc-address", "flag:9090"},
			envName: "GRPC_ADDRESS", envValue: "env:9090", wantDefault: "", wantFile: "file:9090",
			wantFlag: "flag:9090", wantEnv: "env:9090", read: func(c *config.Agent) any { return c.GRPCAddress },
		},
		{
			name: "report interval", json: `{"report_interval":"20s"}`, flagArgs: []string{"-r", "15"},
			envName: "REPORT_INTERVAL", envValue: "25", wantDefault: 10, wantFile: 20,
			wantFlag: 15, wantEnv: 25, read: func(c *config.Agent) any { return c.ReportInterval },
		},
		{
			name: "poll interval", json: `{"poll_interval":"3s"}`, flagArgs: []string{"-p", "4"},
			envName: "POOL_INTERVAL", envValue: "5", wantDefault: 2, wantFile: 3,
			wantFlag: 4, wantEnv: 5, read: func(c *config.Agent) any { return c.PoolInterval },
		},
		{
			name: "key", json: `{"key":"file-key"}`, flagArgs: []string{"-k", "flag-key"},
			envName: "KEY", envValue: "env-key", wantDefault: "", wantFile: "file-key",
			wantFlag: "flag-key", wantEnv: "env-key", read: func(c *config.Agent) any { return c.Key },
		},
		{
			name: "crypto key", json: `{"crypto_key":"file.pem"}`, flagArgs: []string{"-crypto-key", "flag.pem"},
			envName: "CRYPTO_KEY", envValue: "env.pem", wantDefault: "", wantFile: "file.pem",
			wantFlag: "flag.pem", wantEnv: "env.pem", read: func(c *config.Agent) any { return c.CryptoKey },
		},
		{
			name: "gRPC TLS CA", json: `{"grpc_tls_ca":"file-ca.pem"}`, flagArgs: []string{"-grpc-tls-ca", "flag-ca.pem"},
			envName: "GRPC_TLS_CA", envValue: "env-ca.pem", wantDefault: "", wantFile: "file-ca.pem",
			wantFlag: "flag-ca.pem", wantEnv: "env-ca.pem", read: func(c *config.Agent) any { return c.GRPCTLSCA },
		},
		{
			name: "rate limit", json: `{"rate_limit":3}`, flagArgs: []string{"-l", "4"},
			envName: "RATE_LIMIT", envValue: "5", wantDefault: 1, wantFile: 3,
			wantFlag: 4, wantEnv: 5, read: func(c *config.Agent) any { return c.RateLimit },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, test.json)

			t.Run("default", func(t *testing.T) {
				agentConfig, err := parseAgentConfigWithError(nil)
				require.NoError(t, err)
				require.Equal(t, test.wantDefault, test.read(agentConfig))
			})

			t.Run("file", func(t *testing.T) {
				agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath})
				require.NoError(t, err)
				require.Equal(t, test.wantFile, test.read(agentConfig))
			})

			t.Run("flag overrides file", func(t *testing.T) {
				args := append([]string{"-config", filePath}, test.flagArgs...)
				agentConfig, err := parseAgentConfigWithError(args)
				require.NoError(t, err)
				require.Equal(t, test.wantFlag, test.read(agentConfig))
			})

			t.Run("environment overrides flag and file", func(t *testing.T) {
				t.Setenv(test.envName, test.envValue)
				args := append([]string{"-config", filePath}, test.flagArgs...)
				agentConfig, err := parseAgentConfigWithError(args)
				require.NoError(t, err)
				require.Equal(t, test.wantEnv, test.read(agentConfig))
			})
		})
	}
}

func TestParseAgentConfigPollIntervalEnvironmentAliases(t *testing.T) {
	tests := []struct {
		name    string
		primary string
		legacy  string
		want    int
		wantErr bool
	}{
		{name: "primary", primary: "5", want: 5},
		{name: "legacy", legacy: "5", want: 5},
		{name: "primary overrides legacy", primary: "5", legacy: "7", want: 5},
		{name: "empty primary uses legacy", primary: "", legacy: "5", want: 5},
		{name: "empty variables preserve flag and JSON priority", want: 4},
		{name: "invalid primary does not fall back", primary: "invalid", legacy: "5", wantErr: true},
		{name: "invalid selected legacy", legacy: "invalid", wantErr: true},
		{name: "invalid unselected legacy is ignored", primary: "5", legacy: "invalid", want: 5},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, `{"poll_interval":"3s"}`)
			t.Setenv("POLL_INTERVAL", test.primary)
			t.Setenv("POOL_INTERVAL", test.legacy)

			agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath, "-p", "4"})
			if test.wantErr {
				require.Error(t, err)
				require.ErrorContains(t, err, "parse env variables")
				return
			}

			require.NoError(t, err)
			require.Equal(t, test.want, agentConfig.PoolInterval)
		})
	}
}

func TestParseAgentConfigExplicitDefaultOverridesJSON(t *testing.T) {
	resetAgentEnvironment(t)
	filePath := writeAgentConfigFile(t, `{
		"address":"file:8080",
		"report_interval":"20s",
		"poll_interval":"5s",
		"key":"file-key"
	}`)

	agentConfig, err := parseAgentConfigWithError([]string{
		"-config", filePath,
		"-a", "localhost:8080",
	})

	require.NoError(t, err)
	require.Equal(t, "localhost:8080", agentConfig.Address)
	require.Equal(t, 20, agentConfig.ReportInterval)
	require.Equal(t, 5, agentConfig.PoolInterval)
	require.Equal(t, "file-key", agentConfig.Key)
}

func TestParseAgentConfigExplicitZeroOverridesJSON(t *testing.T) {
	resetAgentEnvironment(t)
	filePath := writeAgentConfigFile(t, `{"rate_limit":3}`)

	agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath, "-l", "0"})

	require.ErrorIs(t, err, config.ErrRateLimiterTooLow)
	require.Zero(t, agentConfig.RateLimit)
}

func TestParseAgentConfigExplicitEmptyStringOverridesJSON(t *testing.T) {
	resetAgentEnvironment(t)
	filePath := writeAgentConfigFile(t, `{"key":"file-key"}`)

	agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath, "-k", ""})

	require.NoError(t, err)
	require.Empty(t, agentConfig.Key)
}

func TestParseAgentConfigEmptyJSONPreservesDefaults(t *testing.T) {
	resetAgentEnvironment(t)
	filePath := writeAgentConfigFile(t, `{}`)

	agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath})

	require.NoError(t, err)
	require.Equal(t, &config.Agent{
		Address:        "localhost:8080",
		ReportInterval: 10,
		PoolInterval:   2,
		RateLimit:      1,
	}, agentConfig)
}

func TestParseAgentConfigJSONEmptyStrings(t *testing.T) {
	resetAgentEnvironment(t)
	filePath := writeAgentConfigFile(t, `{"address":"","key":"","crypto_key":""}`)

	agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath})

	require.NoError(t, err)
	require.Empty(t, agentConfig.Address)
	require.Empty(t, agentConfig.Key)
	require.Empty(t, agentConfig.CryptoKey)
}

func TestParseAgentConfigJSONErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "malformed file", content: `{"address":`, want: []string{"decode config file"}},
		{name: "unknown field", content: `{"unknown":true}`, want: []string{"unknown field"}},
		{name: "numeric report interval", content: `{"report_interval":20}`, want: []string{"cannot unmarshal number"}},
		{name: "numeric poll interval", content: `{"poll_interval":5}`, want: []string{"cannot unmarshal number"}},
		{name: "invalid report interval", content: `{"report_interval":"invalid"}`, want: []string{"report_interval", "parse duration"}},
		{name: "invalid poll interval", content: `{"poll_interval":"invalid"}`, want: []string{"poll_interval", "parse duration"}},
		{name: "fractional report interval", content: `{"report_interval":"1500ms"}`, want: []string{"report_interval", "whole number of seconds"}},
		{name: "fractional poll interval", content: `{"poll_interval":"1500ms"}`, want: []string{"poll_interval", "whole number of seconds"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, test.content)

			_, err := parseAgentConfigWithError([]string{"-config", filePath})

			require.Error(t, err)
			require.ErrorContains(t, err, filePath)
			for _, want := range test.want {
				require.ErrorContains(t, err, want)
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		resetAgentEnvironment(t)
		filePath := filepath.Join(t.TempDir(), "missing.json")

		_, err := parseAgentConfigWithError([]string{"-config", filePath})

		require.Error(t, err)
		require.ErrorContains(t, err, filePath)
	})
}

func TestParseAgentConfigJSONValidation(t *testing.T) {
	tests := []struct {
		want    error
		name    string
		content string
	}{
		{name: "zero rate limit", content: `{"rate_limit":0}`, want: config.ErrRateLimiterTooLow},
		{name: "zero poll interval", content: `{"poll_interval":"0s"}`, want: config.ErrPoolIntervalTooLow},
		{name: "zero report interval", content: `{"report_interval":"0s"}`, want: config.ErrReportIntervalTooLow},
		{name: "poll above report", content: `{"poll_interval":"20s","report_interval":"10s"}`, want: config.ErrReportIntervalLowerThanPool},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, test.content)

			_, err := parseAgentConfigWithError([]string{"-config", filePath})

			require.ErrorIs(t, err, test.want)
		})
	}

	t.Run("environment is applied before validation", func(t *testing.T) {
		resetAgentEnvironment(t)
		t.Setenv("RATE_LIMIT", "2")
		filePath := writeAgentConfigFile(t, `{"rate_limit":0}`)

		agentConfig, err := parseAgentConfigWithError([]string{"-config", filePath})

		require.NoError(t, err)
		require.Equal(t, 2, agentConfig.RateLimit)
	})
}

func TestParseAgentConfigFlagPosition(t *testing.T) {
	tests := []struct {
		buildArgs func(string) []string
		name      string
	}{
		{
			name: "config between other flags",
			buildArgs: func(path string) []string {
				return []string{"-k", "flag-key", "-config", path, "-l", "4"}
			},
		},
		{
			name: "config last",
			buildArgs: func(path string) []string {
				return []string{"-k", "flag-key", "-l", "4", "-c", path}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetAgentEnvironment(t)
			filePath := writeAgentConfigFile(t, `{"address":"file:8080","report_interval":"20s","poll_interval":"5s"}`)

			agentConfig, err := parseAgentConfigWithError(test.buildArgs(filePath))

			require.NoError(t, err)
			require.Equal(t, "file:8080", agentConfig.Address)
			require.Equal(t, 20, agentConfig.ReportInterval)
			require.Equal(t, 5, agentConfig.PoolInterval)
			require.Equal(t, "flag-key", agentConfig.Key)
			require.Equal(t, 4, agentConfig.RateLimit)
		})
	}
}

func resetAgentEnvironment(t *testing.T) {
	t.Helper()

	for _, name := range []string{"CONFIG", "ADDRESS", "GRPC_ADDRESS", "REPORT_INTERVAL", "POLL_INTERVAL", "POOL_INTERVAL", "KEY", "CRYPTO_KEY", "GRPC_TLS_CA", "RATE_LIMIT"} {
		t.Setenv(name, "")
	}
}

func writeAgentConfigFile(t *testing.T, content string) string {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), "agent.json")
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))

	return filePath
}

func parseAgentConfigWithError(args []string) (*config.Agent, error) {
	originalCommandLine := flag.CommandLine
	originalArgs := os.Args
	flag.CommandLine = flag.NewFlagSet("agent", flag.ContinueOnError)
	flag.CommandLine.SetOutput(io.Discard)
	os.Args = append([]string{"agent"}, args...)
	defer func() {
		flag.CommandLine = originalCommandLine
		os.Args = originalArgs
	}()

	return config.ParseAgentConfig()
}
