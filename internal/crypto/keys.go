package crypto

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
)

const minRSAKeyBits = 2048

func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	block, err := readPEMBlock(path)
	if err != nil {
		return nil, fmt.Errorf("load public key: %w", err)
	}

	if parsed, parseErr := x509.ParsePKIXPublicKey(block.Bytes); parseErr == nil {
		publicKey, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("load public key %q: expected RSA key, got %T", path, parsed)
		}
		return validatePublicKey(publicKey)
	}

	publicKey, err := x509.ParsePKCS1PublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("load public key %q: parse PKIX or PKCS#1: %w", path, err)
	}

	return validatePublicKey(publicKey)
}

func LoadPrivateKey(path string) (*rsa.PrivateKey, error) {
	block, err := readPEMBlock(path)
	if err != nil {
		return nil, fmt.Errorf("load private key: %w", err)
	}

	if privateKey, parseErr := x509.ParsePKCS1PrivateKey(block.Bytes); parseErr == nil {
		return validatePrivateKey(privateKey)
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("load private key %q: parse PKCS#1 or PKCS#8: %w", path, err)
	}

	privateKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("load private key %q: expected RSA key, got %T", path, parsed)
	}

	return validatePrivateKey(privateKey)
}

func validatePublicKey(publicKey *rsa.PublicKey) (*rsa.PublicKey, error) {
	if publicKey == nil || publicKey.N == nil {
		return nil, errors.New("validate public key: missing RSA modulus")
	}
	if publicKey.N.BitLen() < minRSAKeyBits {
		return nil, fmt.Errorf("validate public key: RSA key must be at least %d bits", minRSAKeyBits)
	}
	return publicKey, nil
}

func validatePrivateKey(privateKey *rsa.PrivateKey) (*rsa.PrivateKey, error) {
	if privateKey == nil {
		return nil, errors.New("validate private key: key is nil")
	}
	if err := privateKey.Validate(); err != nil {
		return nil, fmt.Errorf("validate private key: %w", err)
	}
	if _, err := validatePublicKey(&privateKey.PublicKey); err != nil {
		return nil, fmt.Errorf("validate private key: %w", err)
	}
	return privateKey, nil
}

func readPEMBlock(path string) (*pem.Block, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("key path is empty")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key file %q: %w", path, err)
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("key file %q does not contain a PEM block", path)
	}
	return block, nil
}
