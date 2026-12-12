package config_test

import (
	"flag"
	"io"
	"os"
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
