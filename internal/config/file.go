package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

func loadJSONFile(flagPath string, target any) (string, error) {
	path := flagPath
	if envPath := os.Getenv("CONFIG"); envPath != "" {
		path = envPath
	}
	if path == "" {
		return "", nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return path, fmt.Errorf("read config file %q: %w", path, err)
	}

	if trimmed := bytes.TrimSpace(data); len(trimmed) == 0 || trimmed[0] != '{' {
		return path, fmt.Errorf("decode config file %q: expected JSON object", path)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return path, fmt.Errorf("decode config file %q: %w", path, err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return path, fmt.Errorf("decode config file %q: multiple JSON values", path)
		}
		return path, fmt.Errorf("decode config file %q: %w", path, err)
	}

	return path, nil
}
