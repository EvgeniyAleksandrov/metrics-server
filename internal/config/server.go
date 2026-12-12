package config

import (
	"flag"
	"fmt"

	"github.com/caarlos0/env"
)

type Server struct {
	Address       string `env:"ADDRESS" json:"address"`
	FilePath      string `env:"FILE_STORAGE_PATH" json:"store_file"`
	DatabaseDSN   string `env:"DATABASE_DSN" json:"database_dsn"`
	Key           string `env:"KEY" json:"key"`
	CryptoKey     string `env:"CRYPTO_KEY" json:"crypto_key"`
	AuditFile     string `env:"AUDIT_FILE" json:"audit_file"`
	AuditURL      string `env:"AUDIT_URL" json:"audit_url"`
	PprofAddress  string `env:"PPROF_ADDRESS" json:"pprof_address"`
	StoreInterval int    `env:"STORE_INTERVAL" json:"store_interval"`
	Restore       bool   `env:"RESTORE" json:"restore"`
	PprofEnabled  bool   `env:"PPROF_ENABLED" json:"pprof_enabled"`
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
	flag.StringVar(&serverConfig.AuditFile, "audit-file", serverConfig.AuditFile, "path to audit log file")
	flag.StringVar(&serverConfig.AuditURL, "audit-url", serverConfig.AuditURL, "URL for sending audit logs")
	flag.StringVar(&configPath, "c", "", "Path to JSON configuration file.")
	flag.StringVar(&configPath, "config", "", "Path to JSON configuration file.")

	flag.Parse()

	if _, err := loadJSONFile(configPath, serverConfig); err != nil {
		return nil, err
	}

	flag.Parse()

	if err := env.Parse(serverConfig); err != nil {
		return nil, fmt.Errorf("parse env variables: %w", err)
	}

	return serverConfig, nil
}
