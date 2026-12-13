package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"go.uber.org/zap"
)

func Example_root() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, _ := exampleRequest(server.Client(), http.MethodGet, server.URL+"/", "")
	fmt.Println(status)

	// Output:
	// 200
}

func Example_ping() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, _ := exampleRequest(server.Client(), http.MethodGet, server.URL+"/ping", "")
	fmt.Println(status)

	// Output:
	// 200
}

func Example_updatePath() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, _ := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/update/gauge/Alloc/12.5",
		"",
	)
	fmt.Println(status)

	// Output:
	// 200
}

func Example_updateJSON() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, body := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/update/",
		`{"id":"Alloc","type":"gauge","value":12.5}`,
	)
	fmt.Println(status)
	fmt.Println(body)

	// Output:
	// 200
	// {}
}

func Example_updateBatch() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, body := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/updates/",
		`[
			{"id":"Alloc","type":"gauge","value":12.5},
			{"id":"PollCount","type":"counter","delta":1}
		]`,
	)
	fmt.Println(status)
	fmt.Println(body)

	// Output:
	// 200
	// {}
}

func Example_valuePath() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, _ := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/update/counter/PollCount/3",
		"",
	)
	if status != http.StatusOK {
		panic(fmt.Sprintf("seed metric: status %d", status))
	}

	status, body := exampleRequest(server.Client(), http.MethodGet, server.URL+"/value/counter/PollCount", "")
	fmt.Println(status)
	fmt.Println(body)

	// Output:
	// 200
	// 3
}

func Example_valueJSON() {
	server, cleanup := newExampleServer()
	defer cleanup()

	status, _ := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/update/",
		`{"id":"Alloc","type":"gauge","value":12.5}`,
	)
	if status != http.StatusOK {
		panic(fmt.Sprintf("seed metric: status %d", status))
	}

	status, body := exampleRequest(
		server.Client(),
		http.MethodPost,
		server.URL+"/value/",
		`{"id":"Alloc","type":"gauge"}`,
	)
	fmt.Println(status)
	fmt.Println(body)

	// Output:
	// 200
	// {"id":"Alloc","type":"gauge","value":12.5}
}

func newExampleServer() (*httptest.Server, func()) {
	tempDir, err := os.MkdirTemp("", "metrics-server-example-")
	if err != nil {
		panic(err)
	}

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(tempDir, "metrics.json"),
		Restore:       false,
	}, zap.NewNop())
	if err != nil {
		_ = os.RemoveAll(tempDir)
		panic(err)
	}

	httpServer := httptest.NewServer(server.httpServer.Handler)

	return httpServer, func() {
		httpServer.Close()
		_ = server.storage.Close()
		if err := os.RemoveAll(tempDir); err != nil {
			panic(err)
		}
	}
}

func exampleRequest(client *http.Client, method, url, body string) (int, string) {
	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		panic(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		panic(err)
	}

	return resp.StatusCode, strings.TrimSpace(string(data))
}
