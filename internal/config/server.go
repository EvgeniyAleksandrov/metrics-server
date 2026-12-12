package config

import (
	"flag"
	"fmt"

	"github.com/caarlos0/env"
)

type Server struct {
	Address       string `env:"ADDRESS"`
	FilePath      string `env:"FILE_STORAGE_PATH"`
	DatabaseDSN   string `env:"DATABASE_DSN"`
	Key           string `env:"KEY"`
	CryptoKey     string `env:"CRYPTO_KEY"`
	AuditFile     string `env:"AUDIT_FILE"`
	AuditURL      string `env:"AUDIT_URL"`
	PprofAddress  string `env:"PPROF_ADDRESS"`
	StoreInterval int    `env:"STORE_INTERVAL"`
	Restore       bool   `env:"RESTORE"`
	PprofEnabled  bool   `env:"PPROF_ENABLED"`
}

func ParseServerConfig() (*Server, error) {
	serverConfig := &Server{PprofAddress: ":6060"}

	flag.StringVar(
		&serverConfig.Address,
		"a",
		"localhost:8080",
		"The address and port on which the server listens for connections.",
	)

	flag.IntVar(&serverConfig.StoreInterval, "i", 300, "intervale for save storage to disk")
	flag.StringVar(&serverConfig.FilePath, "f", "db.json", "storage file path")
	flag.BoolVar(&serverConfig.Restore, "r", true, "need to restore data from file")
	flag.StringVar(&serverConfig.DatabaseDSN, "d", "", "postgress database connection string")
	flag.StringVar(&serverConfig.Key, "k", "", "key for check hash")
	flag.StringVar(&serverConfig.CryptoKey, "crypto-key", "", "path to private RSA key for request decryption")
	flag.StringVar(&serverConfig.AuditFile, "audit-file", "", "path to audit log file")
	flag.StringVar(&serverConfig.AuditURL, "audit-url", "", "URL for sending audit logs")

	flag.Parse()

	if err := env.Parse(serverConfig); err != nil {
		return nil, fmt.Errorf("parse env variables: %w", err)
	}

	return serverConfig, nil
}
