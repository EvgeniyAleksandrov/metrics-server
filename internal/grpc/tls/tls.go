package tls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"time"

	"google.golang.org/grpc/credentials"
)

const minTLSVersion = tls.VersionTLS12

// ServerCredentials загружает заданную PEM-пару или генерирует самоподписанный сертификат.
func ServerCredentials(certFile, keyFile string) (credentials.TransportCredentials, bool, error) {
	switch {
	case certFile == "" && keyFile == "":
		certificate, err := generateSelfSigned()
		if err != nil {
			return nil, false, err
		}
		return credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{certificate},
			MinVersion:   minTLSVersion,
		}), true, nil
	case certFile == "" || keyFile == "":
		return nil, false, errors.New("both gRPC TLS certificate and key must be provided")
	default:
		creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
		if err != nil {
			return nil, false, fmt.Errorf("load gRPC TLS certificate %q: %w", certFile, err)
		}
		return creds, false, nil
	}
}

// ClientCredentials настраивает проверку CA либо TLS без проверки подлинности сервера, если CA не задан.
func ClientCredentials(caFile string) (credentials.TransportCredentials, error) {
	if caFile == "" {
		return credentials.NewTLS(&tls.Config{
			//nolint:gosec // Учебный fallback: шифрование без аутентификации сервера сопровождается предупреждением.
			InsecureSkipVerify: true,
			MinVersion:         minTLSVersion,
		}), nil
	}

	creds, err := credentials.NewClientTLSFromFile(caFile, "")
	if err != nil {
		return nil, fmt.Errorf("load gRPC CA certificate %q: %w", caFile, err)
	}
	return creds, nil
}

func generateSelfSigned() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate gRPC TLS key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate gRPC certificate serial: %w", err)
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "metrics-server-grpc"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if hostname, hostnameErr := os.Hostname(); hostnameErr == nil && hostname != "" {
		template.DNSNames = append(template.DNSNames, hostname)
	}
	template.IPAddresses = append(template.IPAddresses, localIPs()...)

	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create gRPC certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshal gRPC TLS key: %w", err)
	}

	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	certificate, err := tls.X509KeyPair(certificatePEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("assemble gRPC TLS key pair: %w", err)
	}
	return certificate, nil
}

func localIPs() []net.IP {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}

	var result []net.IP
	for _, address := range addresses {
		var ip net.IP
		switch value := address.(type) {
		case *net.IPNet:
			ip = value.IP
		case *net.IPAddr:
			ip = value.IP
		}
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		result = append(result, ip)
	}
	return result
}
