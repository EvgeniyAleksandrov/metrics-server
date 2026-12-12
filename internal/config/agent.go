package config

import (
	"errors"
	"flag"
	"fmt"

	"github.com/caarlos0/env"
)

var (
	ErrRateLimiterTooLow           = errors.New("too low num of rate limiter")
	ErrPoolIntervalTooLow          = errors.New("too low pool interval")
	ErrReportIntervalTooLow        = errors.New("too low Report interval")
	ErrReportIntervalLowerThanPool = errors.New("report interval lower then pool interval")
)

type Agent struct {
	Address        string `env:"ADDRESS" json:"address"`
	Key            string `env:"KEY" json:"key"`
	CryptoKey      string `env:"CRYPTO_KEY" json:"crypto_key"`
	ReportInterval int    `env:"REPORT_INTERVAL" json:"report_interval"`
	PoolInterval   int    `env:"POOL_INTERVAL" json:"poll_interval"`
	RateLimit      int    `env:"RATE_LIMIT" json:"rate_limit"`
}

func ParseAgentConfig() (*Agent, error) {
	agentConfig := &Agent{
		Address:        "localhost:8080",
		ReportInterval: 10,
		PoolInterval:   2,
		RateLimit:      1,
	}
	var configPath string

	flag.StringVar(&agentConfig.Address, "a", agentConfig.Address, "Server's address and port.")
	flag.IntVar(&agentConfig.PoolInterval, "p", agentConfig.PoolInterval, "Metric collection interval.")
	flag.IntVar(&agentConfig.ReportInterval, "r", agentConfig.ReportInterval, "Report sending interval.")
	flag.StringVar(&agentConfig.Key, "k", agentConfig.Key, "Key for sha256 hashing data.")
	flag.StringVar(&agentConfig.CryptoKey, "crypto-key", agentConfig.CryptoKey, "Path to public RSA key for request encryption.")
	flag.IntVar(&agentConfig.RateLimit, "l", agentConfig.RateLimit, "Number of send metric workers.")
	flag.StringVar(&configPath, "c", "", "Path to JSON configuration file.")
	flag.StringVar(&configPath, "config", "", "Path to JSON configuration file.")

	flag.Parse()

	if _, err := loadJSONFile(configPath, agentConfig); err != nil {
		return nil, err
	}

	flag.Parse()

	if err := env.Parse(agentConfig); err != nil {
		return nil, fmt.Errorf("parse env variables: %w", err)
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
