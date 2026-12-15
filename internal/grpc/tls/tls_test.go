package tls

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials"
)

func TestServerCredentialsRequiresCompletePair(t *testing.T) {
	for _, test := range []struct {
		name     string
		certFile string
		keyFile  string
	}{
		{name: "certificate only", certFile: "server.crt"},
		{name: "key only", keyFile: "server.key"},
	} {
		t.Run(test.name, func(t *testing.T) {
			creds, generated, err := ServerCredentials(test.certFile, test.keyFile)
			require.Error(t, err)
			require.Nil(t, creds)
			require.False(t, generated)
		})
	}
}

func TestServerCredentialsRejectsInvalidFiles(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	creds, generated, err := ServerCredentials(missing+".crt", missing+".key")
	require.Error(t, err)
	require.Nil(t, creds)
	require.False(t, generated)

	directory := t.TempDir()
	certFile := filepath.Join(directory, "server.crt")
	keyFile := filepath.Join(directory, "server.key")
	require.NoError(t, os.WriteFile(certFile, []byte("invalid"), 0o600))
	require.NoError(t, os.WriteFile(keyFile, []byte("invalid"), 0o600))
	creds, generated, err = ServerCredentials(certFile, keyFile)
	require.Error(t, err)
	require.Nil(t, creds)
	require.False(t, generated)
}

func TestGeneratedCertificateContainsLocalSANs(t *testing.T) {
	certificate, err := generateSelfSigned()
	require.NoError(t, err)
	require.NotEmpty(t, certificate.Certificate)

	parsed, err := x509.ParseCertificate(certificate.Certificate[0])
	require.NoError(t, err)
	require.Contains(t, parsed.DNSNames, "localhost")
	require.True(t, parsed.IPAddresses[0].Equal(net.IPv4(127, 0, 0, 1)))
	require.Contains(t, parsed.IPAddresses, net.IPv6loopback)
}

func TestTLSGeneratedCertificateFallback(t *testing.T) {
	serverCreds, generated, err := ServerCredentials("", "")
	require.NoError(t, err)
	require.True(t, generated)
	clientCreds, err := ClientCredentials("")
	require.NoError(t, err)

	authInfo, serverErr, clientErr := handshake(t, serverCreds, clientCreds)

	require.NoError(t, clientErr)
	require.NoError(t, serverErr)
	tlsInfo, ok := authInfo.(credentials.TLSInfo)
	require.True(t, ok)
	require.GreaterOrEqual(t, tlsInfo.State.Version, uint16(tls.VersionTLS12))
}

func TestTLSExplicitCertificateWithCA(t *testing.T) {
	certFile, keyFile := writeTestCertificate(t)
	serverCreds, generated, err := ServerCredentials(certFile, keyFile)
	require.NoError(t, err)
	require.False(t, generated)
	clientCreds, err := ClientCredentials(certFile)
	require.NoError(t, err)

	_, serverErr, clientErr := handshake(t, serverCreds, clientCreds)

	require.NoError(t, clientErr)
	require.NoError(t, serverErr)
}

func TestTLSRejectsWrongCA(t *testing.T) {
	certFile, keyFile := writeTestCertificate(t)
	wrongCA, _ := writeTestCertificate(t)
	serverCreds, _, err := ServerCredentials(certFile, keyFile)
	require.NoError(t, err)
	clientCreds, err := ClientCredentials(wrongCA)
	require.NoError(t, err)

	_, serverErr, clientErr := handshake(t, serverCreds, clientCreds)

	require.Error(t, clientErr)
	require.Error(t, serverErr)
}

func TestClientCredentialsRejectsInvalidCA(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-ca.pem")
	creds, err := ClientCredentials(missing)
	require.Error(t, err)
	require.Nil(t, creds)

	invalid := filepath.Join(t.TempDir(), "invalid-ca.pem")
	require.NoError(t, os.WriteFile(invalid, []byte("invalid"), 0o600))
	creds, err = ClientCredentials(invalid)
	require.Error(t, err)
	require.Nil(t, creds)
}

func handshake(
	t *testing.T,
	serverCreds, clientCreds credentials.TransportCredentials,
) (credentials.AuthInfo, error, error) {
	t.Helper()
	serverRaw, clientRaw := net.Pipe()
	deadline := time.Now().Add(5 * time.Second)
	require.NoError(t, serverRaw.SetDeadline(deadline))
	require.NoError(t, clientRaw.SetDeadline(deadline))

	serverResult := make(chan error, 1)
	go func() {
		_, _, err := serverCreds.ServerHandshake(serverRaw)
		_ = serverRaw.Close()
		serverResult <- err
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, authInfo, clientErr := clientCreds.ClientHandshake(ctx, "localhost", clientRaw)
	_ = clientRaw.Close()

	select {
	case serverErr := <-serverResult:
		return authInfo, serverErr, clientErr
	case <-time.After(5 * time.Second):
		t.Fatal("TLS handshake did not finish")
		return nil, nil, nil
	}
}

func writeTestCertificate(t *testing.T) (string, string) {
	t.Helper()
	certificate, err := generateSelfSigned()
	require.NoError(t, err)

	keyDER, err := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey)
	require.NoError(t, err)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	directory := t.TempDir()
	certFile := filepath.Join(directory, "server.crt")
	keyFile := filepath.Join(directory, "server.key")
	require.NoError(t, os.WriteFile(certFile, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyFile, keyPEM, 0o600))
	return certFile, keyFile
}
