package main

import (
	"bytes"
	"flag"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const serverHelperProcessEnv = "METRICS_SERVER_HELPER_PROCESS"

func TestServerHandlesShutdownSignals(t *testing.T) {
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
			address := availableServerAddress(t)
			filePath := filepath.Join(t.TempDir(), "metrics.json")
			command := exec.Command(os.Args[0], "-test.run=^TestServerHelperProcess$")
			command.Env = serverHelperEnvironment(address, filePath)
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
				return strings.Contains(output.String(), "Server is started")
			}, 5*time.Second, 10*time.Millisecond, output.String())
			require.NoError(t, command.Process.Signal(test.signal))

			select {
			case err := <-waitDone:
				require.NoError(t, err, output.String())
			case <-time.After(5 * time.Second):
				t.Fatal("server did not exit after signal", output.String())
			}
			require.Contains(t, output.String(), "Shutting down servers gracefully...")
			require.FileExists(t, filePath)
		})
	}
}

func TestServerHelperProcess(t *testing.T) {
	if os.Getenv(serverHelperProcessEnv) != "1" {
		return
	}

	flag.CommandLine = flag.NewFlagSet("server", flag.ExitOnError)
	os.Args = []string{"server"}
	main()
}

func availableServerAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

func serverHelperEnvironment(address, filePath string) []string {
	overrides := map[string]string{
		serverHelperProcessEnv: "1",
		"ADDRESS":              address,
		"AUDIT_FILE":           "",
		"AUDIT_URL":            "",
		"CRYPTO_KEY":           "",
		"DATABASE_DSN":         "",
		"FILE_STORAGE_PATH":    filePath,
		"KEY":                  "",
		"PPROF_ENABLED":        "false",
		"RESTORE":              "false",
		"STORE_FILE":           "",
		"STORE_INTERVAL":       "3600",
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
