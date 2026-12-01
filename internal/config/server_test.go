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

func parseServerConfig(t *testing.T, args []string) *config.Server {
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

	serverConfig, err := config.ParseServerConfig()
	require.NoError(t, err)

	return serverConfig
}
