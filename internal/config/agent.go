package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/caarlos0/env"
)

var (
	ErrRateLimiterTooLow           = errors.New("too low num of rate limiter")
	ErrPoolIntervalTooLow          = errors.New("too low pool interval")
	ErrReportIntervalTooLow        = errors.New("too low Report interval")
	ErrReportIntervalLowerThanPool = errors.New("report interval lower then pool interval")
)

type Agent struct {
	Address        string `env:"ADDRESS"`
	GRPCAddress    string `env:"GRPC_ADDRESS"`
	Key            string `env:"KEY"`
	CryptoKey      string `env:"CRYPTO_KEY"`
	GRPCTLSCA      string `env:"GRPC_TLS_CA"`
	ReportInterval int    `env:"REPORT_INTERVAL"`
	PoolInterval   int    `env:"POLL_INTERVAL"`
	RateLimit      int    `env:"RATE_LIMIT"`
}

type agentJSON struct {
	Address        string `json:"address"`
	GRPCAddress    string `json:"grpc_address"`
	Key            string `json:"key"`
	CryptoKey      string `json:"crypto_key"`
	GRPCTLSCA      string `json:"grpc_tls_ca"`
	ReportInterval string `json:"report_interval"`
	PoolInterval   string `json:"poll_interval"`
	RateLimit      int    `json:"rate_limit"`
}

func newAgentJSON(agentConfig *Agent) agentJSON {
	return agentJSON{
		Address:        agentConfig.Address,
		GRPCAddress:    agentConfig.GRPCAddress,
		Key:            agentConfig.Key,
		CryptoKey:      agentConfig.CryptoKey,
		GRPCTLSCA:      agentConfig.GRPCTLSCA,
		ReportInterval: (time.Duration(agentConfig.ReportInterval) * time.Second).String(),
		PoolInterval:   (time.Duration(agentConfig.PoolInterval) * time.Second).String(),
		RateLimit:      agentConfig.RateLimit,
	}
}

func (c agentJSON) apply(path string, agentConfig *Agent) error {
	reportInterval, err := parseJSONDuration(c.ReportInterval)
	if err != nil {
		return fmt.Errorf("decode config file %q: field %q: %w", path, "report_interval", err)
	}
	poolInterval, err := parseJSONDuration(c.PoolInterval)
	if err != nil {
		return fmt.Errorf("decode config file %q: field %q: %w", path, "poll_interval", err)
	}

	*agentConfig = Agent{
		Address:        c.Address,
		GRPCAddress:    c.GRPCAddress,
		Key:            c.Key,
		CryptoKey:      c.CryptoKey,
		GRPCTLSCA:      c.GRPCTLSCA,
		ReportInterval: reportInterval,
		PoolInterval:   poolInterval,
		RateLimit:      c.RateLimit,
	}

	return nil
}

func ParseAgentConfig() (*Agent, error) {
	agentConfig := &Agent{
		Address:        "localhost:8080",
		ReportInterval: 10,
		PoolInterval:   2,
		RateLimit:      1,
	}
	var configPath string

	flag.StringVar(&agentConfig.Address, "a", agentConfig.Address, "Server's HTTP address and port.")
	flag.StringVar(&agentConfig.GRPCAddress, "g", agentConfig.GRPCAddress, "Server's gRPC address; enables gRPC instead of HTTP.")
	flag.StringVar(&agentConfig.GRPCAddress, "grpc-address", agentConfig.GRPCAddress, "Server's gRPC address (alias for -g).")
	flag.IntVar(&agentConfig.PoolInterval, "p", agentConfig.PoolInterval, "Metric collection interval.")
	flag.IntVar(&agentConfig.ReportInterval, "r", agentConfig.ReportInterval, "Report sending interval.")
	flag.StringVar(&agentConfig.Key, "k", agentConfig.Key, "Key for sha256 hashing data.")
	flag.StringVar(&agentConfig.CryptoKey, "crypto-key", agentConfig.CryptoKey, "Path to public RSA key for request encryption.")
	flag.StringVar(&agentConfig.GRPCTLSCA, "grpc-tls-ca", agentConfig.GRPCTLSCA, "Path to PEM CA certificate for gRPC server verification.")
	flag.IntVar(&agentConfig.RateLimit, "l", agentConfig.RateLimit, "Number of send batch workers.")
	flag.StringVar(&configPath, "c", "", "Path to JSON configuration file.")
	flag.StringVar(&configPath, "config", "", "Path to JSON configuration file.")

	flag.Parse()

	explicitFlags := captureExplicitFlags(flag.CommandLine)

	jsonConfig := newAgentJSON(agentConfig)
	path, err := loadJSONFile(configPath, &jsonConfig)
	if err != nil {
		return nil, err
	}
	if path != "" {
		if err := jsonConfig.apply(path, agentConfig); err != nil {
			return nil, err
		}
	}

	if err := explicitFlags.restore(flag.CommandLine); err != nil {
		return nil, err
	}

	if err := env.Parse(agentConfig); err != nil {
		return nil, fmt.Errorf("parse env variables: %w", err)
	}

	if os.Getenv("POLL_INTERVAL") == "" {
		if legacyPoolInterval := os.Getenv("POOL_INTERVAL"); legacyPoolInterval != "" {
			value, err := strconv.Atoi(legacyPoolInterval)
			if err != nil {
				return nil, fmt.Errorf("parse env variables: %w", err)
			}
			agentConfig.PoolInterval = value
		}
	}

	validationErrors := make([]error, 0)

	if agentConfig.RateLimit < 1 {
		validationErrors = append(validationErrors, ErrRateLimiterTooLow)
	}

	if agentConfig.PoolInterval < 1 {
		validationErrors = append(validationErrors, ErrPoolIntervalTooLow)
	}

	if agentConfig.ReportInterval < 1 {
		validationErrors = append(validationErrors, ErrReportIntervalTooLow)
	}

	if agentConfig.PoolInterval > agentConfig.ReportInterval {
		validationErrors = append(validationErrors, ErrReportIntervalLowerThanPool)
	}

	return agentConfig, errors.Join(validationErrors...)
}
