package config

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/caarlos0/env"
)

type Server struct {
	Address       string `env:"ADDRESS"`
	FilePath      string `env:"STORE_FILE"`
	DatabaseDSN   string `env:"DATABASE_DSN"`
	Key           string `env:"KEY"`
	CryptoKey     string `env:"CRYPTO_KEY"`
	TrustedSubnet string `env:"TRUSTED_SUBNET"`
	AuditFile     string `env:"AUDIT_FILE"`
	AuditURL      string `env:"AUDIT_URL"`
	PprofAddress  string `env:"PPROF_ADDRESS"`
	StoreInterval int    `env:"STORE_INTERVAL"`
	Restore       bool   `env:"RESTORE"`
	PprofEnabled  bool   `env:"PPROF_ENABLED"`
}

type serverJSON struct {
	Address       string `json:"address"`
	FilePath      string `json:"store_file"`
	DatabaseDSN   string `json:"database_dsn"`
	Key           string `json:"key"`
	CryptoKey     string `json:"crypto_key"`
	TrustedSubnet string `json:"trusted_subnet"`
	AuditFile     string `json:"audit_file"`
	AuditURL      string `json:"audit_url"`
	PprofAddress  string `json:"pprof_address"`
	StoreInterval string `json:"store_interval"`
	Restore       bool   `json:"restore"`
	PprofEnabled  bool   `json:"pprof_enabled"`
}

func newServerJSON(serverConfig *Server) serverJSON {
	return serverJSON{
		Address:       serverConfig.Address,
		FilePath:      serverConfig.FilePath,
		DatabaseDSN:   serverConfig.DatabaseDSN,
		Key:           serverConfig.Key,
		CryptoKey:     serverConfig.CryptoKey,
		TrustedSubnet: serverConfig.TrustedSubnet,
		AuditFile:     serverConfig.AuditFile,
		AuditURL:      serverConfig.AuditURL,
		PprofAddress:  serverConfig.PprofAddress,
		StoreInterval: (time.Duration(serverConfig.StoreInterval) * time.Second).String(),
		Restore:       serverConfig.Restore,
		PprofEnabled:  serverConfig.PprofEnabled,
	}
}

func (c serverJSON) apply(path string, serverConfig *Server) error {
	storeInterval, err := parseJSONDuration(c.StoreInterval)
	if err != nil {
		return fmt.Errorf("decode config file %q: field %q: %w", path, "store_interval", err)
	}

	*serverConfig = Server{
		Address:       c.Address,
		FilePath:      c.FilePath,
		DatabaseDSN:   c.DatabaseDSN,
		Key:           c.Key,
		CryptoKey:     c.CryptoKey,
		TrustedSubnet: c.TrustedSubnet,
		AuditFile:     c.AuditFile,
		AuditURL:      c.AuditURL,
		PprofAddress:  c.PprofAddress,
		StoreInterval: storeInterval,
		Restore:       c.Restore,
		PprofEnabled:  c.PprofEnabled,
	}

	return nil
}

func ParseServerConfig() (*Server, error) {
	serverConfig := &Server{
		Address:       "localhost:8080",
		FilePath:      "db.json",
		PprofAddress:  ":6060",
		StoreInterval: 300,
		Restore:       true,
	}
	var configPath string

	flag.StringVar(
		&serverConfig.Address,
		"a",
		serverConfig.Address,
		"The address and port on which the server listens for connections.",
	)

	flag.IntVar(&serverConfig.StoreInterval, "i", serverConfig.StoreInterval, "intervale for save storage to disk")
	flag.StringVar(&serverConfig.FilePath, "f", serverConfig.FilePath, "storage file path")
	flag.BoolVar(&serverConfig.Restore, "r", serverConfig.Restore, "need to restore data from file")
	flag.StringVar(&serverConfig.DatabaseDSN, "d", serverConfig.DatabaseDSN, "postgress database connection string")
	flag.StringVar(&serverConfig.Key, "k", serverConfig.Key, "key for check hash")
	flag.StringVar(&serverConfig.CryptoKey, "crypto-key", serverConfig.CryptoKey, "path to private RSA key for request decryption")
	flag.StringVar(&serverConfig.TrustedSubnet, "t", serverConfig.TrustedSubnet, "comma-separated trusted CIDR subnets")
	flag.StringVar(&serverConfig.AuditFile, "audit-file", serverConfig.AuditFile, "path to audit log file")
	flag.StringVar(&serverConfig.AuditURL, "audit-url", serverConfig.AuditURL, "URL for sending audit logs")
	flag.StringVar(&configPath, "c", "", "Path to JSON configuration file.")
	flag.StringVar(&configPath, "config", "", "Path to JSON configuration file.")

	flag.Parse()

	explicitFlags := captureExplicitFlags(flag.CommandLine)

	jsonConfig := newServerJSON(serverConfig)
	path, err := loadJSONFile(configPath, &jsonConfig)
	if err != nil {
		return nil, err
	}
	if path != "" {
		if err := jsonConfig.apply(path, serverConfig); err != nil {
			return nil, err
		}
	}

	if err := explicitFlags.restore(flag.CommandLine); err != nil {
		return nil, err
	}

	if err := env.Parse(serverConfig); err != nil {
		return nil, fmt.Errorf("parse env variables: %w", err)
	}

	if os.Getenv("STORE_FILE") == "" {
		if legacyFilePath := os.Getenv("FILE_STORAGE_PATH"); legacyFilePath != "" {
			serverConfig.FilePath = legacyFilePath
		}
	}

	return serverConfig, nil
}
