package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadJSONFile(t *testing.T) {
	t.Run("no path", func(t *testing.T) {
		t.Setenv("CONFIG", "")
		target := struct {
			Address string `json:"address"`
		}{Address: "default"}

		path, err := loadJSONFile("", &target)

		require.NoError(t, err)
		require.Empty(t, path)
		require.Equal(t, "default", target.Address)
	})

	t.Run("flag path", func(t *testing.T) {
		t.Setenv("CONFIG", "")
		filePath := writeConfigFile(t, "config.json", `{"address":"file:8080"}`)
		var target struct {
			Address string `json:"address"`
		}

		path, err := loadJSONFile(filePath, &target)

		require.NoError(t, err)
		require.Equal(t, filePath, path)
		require.Equal(t, "file:8080", target.Address)
	})

	t.Run("environment overrides flag path", func(t *testing.T) {
		flagPath := writeConfigFile(t, "flag.json", `{"address":"flag:8080"}`)
		envPath := writeConfigFile(t, "env.json", `{"address":"env:8080"}`)
		t.Setenv("CONFIG", envPath)
		var target struct {
			Address string `json:"address"`
		}

		path, err := loadJSONFile(flagPath, &target)

		require.NoError(t, err)
		require.Equal(t, envPath, path)
		require.Equal(t, "env:8080", target.Address)
	})
}

func TestLoadJSONFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "malformed JSON", content: `{"address":`, want: "unexpected EOF"},
		{name: "unknown field", content: `{"unknown":true}`, want: "unknown"},
		{name: "multiple objects", content: `{} {}`, want: "multiple JSON values"},
		{name: "array", content: `[]`, want: "expected JSON object"},
		{name: "null", content: `null`, want: "expected JSON object"},
		{name: "empty", content: "", want: "expected JSON object"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CONFIG", "")
			filePath := writeConfigFile(t, "config.json", test.content)
			var target struct{}

			path, err := loadJSONFile(filePath, &target)

			require.Error(t, err)
			require.Equal(t, filePath, path)
			require.ErrorContains(t, err, filePath)
			require.ErrorContains(t, err, test.want)
		})
	}

	t.Run("missing file", func(t *testing.T) {
		t.Setenv("CONFIG", "")
		filePath := filepath.Join(t.TempDir(), "missing.json")
		var target struct{}

		path, err := loadJSONFile(filePath, &target)

		require.Error(t, err)
		require.Equal(t, filePath, path)
		require.ErrorContains(t, err, filePath)
	})
}

func writeConfigFile(t *testing.T, name, content string) string {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))

	return filePath
}
