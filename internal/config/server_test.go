package config_test

import (
	"flag"
	"io"
	"os"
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
