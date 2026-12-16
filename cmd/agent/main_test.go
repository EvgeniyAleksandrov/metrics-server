package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const agentHelperProcessEnv = "METRICS_AGENT_HELPER_PROCESS"

func TestAgentHandlesShutdownSignals(t *testing.T) {
	tests := []struct {
		name   string
		signal syscall.Signal
	}{
		{name: "SIGTERM", signal: syscall.SIGTERM},
		{name: "SIGINT", signal: syscall.SIGINT},
		{name: "SIGQUIT", signal: syscall.SIGQUIT},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := exec.Command(os.Args[0], "-test.run=^TestAgentHelperProcess$")
			command.Env = agentHelperEnvironment()
			output := &lockedBuffer{}
			command.Stdout = output
			command.Stderr = output

			require.NoError(t, command.Start())
			t.Cleanup(func() { _ = command.Process.Kill() })
			waitDone := make(chan error, 1)
			go func() {
				waitDone <- command.Wait()
			}()

			require.Eventually(t, func() bool {
				return strings.Contains(output.String(), "Agent started")
			}, 5*time.Second, 10*time.Millisecond, output.String())
			require.NoError(t, command.Process.Signal(test.signal))

			select {
			case err := <-waitDone:
				require.NoError(t, err, output.String())
			case <-time.After(5 * time.Second):
				t.Fatal("agent did not exit after signal", output.String())
			}
			require.Contains(t, output.String(), "Agent finished")
		})
	}
}

func TestAgentHelperProcess(t *testing.T) {
	if os.Getenv(agentHelperProcessEnv) != "1" {
		return
	}

	flag.CommandLine = flag.NewFlagSet("agent", flag.ExitOnError)
	os.Args = []string{"agent"}
	main()
}

func agentHelperEnvironment() []string {
	overrides := map[string]string{
		agentHelperProcessEnv: "1",
		"ADDRESS":             "invalid-address",
		"GRPC_ADDRESS":        "",
		"GRPC_TLS_CA":         "",
		"CRYPTO_KEY":          "",
		"KEY":                 "",
		"POLL_INTERVAL":       "",
		"POOL_INTERVAL":       "3600",
		"RATE_LIMIT":          "1",
		"REPORT_INTERVAL":     "3600",
	}

	environment := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, overridden := overrides[key]; !overridden {
			environment = append(environment, entry)
		}
	}
	for key, value := range overrides {
		environment = append(environment, key+"="+value)
	}

	return environment
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.String()
}
