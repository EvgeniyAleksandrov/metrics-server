package crypto_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"testing"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/stretchr/testify/require"
)

var (
	testKeyOnce sync.Once
	testKey     *rsa.PrivateKey
	testKeyErr  error
)

func TestLoadPublicKeyFormats(t *testing.T) {
	privateKey := testPrivateKey(t)
	pkix, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	require.NoError(t, err)

	tests := map[string]struct {
		blockType string
		der       []byte
	}{
		"PKIX":  {blockType: "PUBLIC KEY", der: pkix},
		"PKCS1": {blockType: "RSA PUBLIC KEY", der: x509.MarshalPKCS1PublicKey(&privateKey.PublicKey)},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			path := writePEMFile(t, test.blockType, test.der)
			publicKey, err := metriccrypto.LoadPublicKey(path)
			require.NoError(t, err)
			require.True(t, publicKey.Equal(&privateKey.PublicKey))
		})
	}
}

func TestLoadPrivateKeyFormats(t *testing.T) {
	privateKey := testPrivateKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)

	tests := map[string]struct {
		blockType string
		der       []byte
	}{
		"PKCS1": {blockType: "RSA PRIVATE KEY", der: x509.MarshalPKCS1PrivateKey(privateKey)},
		"PKCS8": {blockType: "PRIVATE KEY", der: pkcs8},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			path := writePEMFile(t, test.blockType, test.der)
			loaded, err := metriccrypto.LoadPrivateKey(path)
			require.NoError(t, err)
			require.True(t, loaded.Equal(privateKey))
		})
	}
}

func TestLoadKeyRejectsSmallRSAKeys(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)

	pkix, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	require.NoError(t, err)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)

	_, err = metriccrypto.LoadPublicKey(writePEMFile(t, "PUBLIC KEY", pkix))
	require.ErrorContains(t, err, "at least 2048 bits")

	_, err = metriccrypto.LoadPrivateKey(writePEMFile(t, "PRIVATE KEY", pkcs8))
	require.ErrorContains(t, err, "at least 2048 bits")
}

func TestLoadPrivateKeyRejectsInvalidRSAKey(t *testing.T) {
	original := testPrivateKey(t)
	invalid := new(rsa.PrivateKey)
	*invalid = *original
	invalid.D = big.NewInt(3)

	_, err := metriccrypto.LoadPrivateKey(writePEMFile(t, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(invalid)))
	require.Error(t, err)
}

func TestLoadKeyRejectsNonRSAKeys(t *testing.T) {
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	publicDER, err := x509.MarshalPKIXPublicKey(&ecdsaKey.PublicKey)
	require.NoError(t, err)
	privateDER, err := x509.MarshalPKCS8PrivateKey(ecdsaKey)
	require.NoError(t, err)

	_, err = metriccrypto.LoadPublicKey(writePEMFile(t, "PUBLIC KEY", publicDER))
	require.ErrorContains(t, err, "expected RSA key")

	_, err = metriccrypto.LoadPrivateKey(writePEMFile(t, "PRIVATE KEY", privateDER))
	require.ErrorContains(t, err, "expected RSA key")
}

func TestLoadKeyFileErrors(t *testing.T) {
	privateKey := testPrivateKey(t)
	pkix, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	require.NoError(t, err)
	publicPath := writePEMFile(t, "PUBLIC KEY", pkix)
	privatePath := writePEMFile(t, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(privateKey))

	notPEM := filepath.Join(t.TempDir(), "not-pem")
	require.NoError(t, os.WriteFile(notPEM, []byte("not a pem"), 0o600))
	missing := filepath.Join(t.TempDir(), "missing.pem")

	tests := map[string]struct {
		path string
	}{
		"empty path":   {path: ""},
		"missing file": {path: missing},
		"not PEM":      {path: notPEM},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := metriccrypto.LoadPublicKey(test.path)
			require.Error(t, err)
			_, err = metriccrypto.LoadPrivateKey(test.path)
			require.Error(t, err)
		})
	}

	t.Run("swapped keys", func(t *testing.T) {
		_, err := metriccrypto.LoadPublicKey(privatePath)
		require.Error(t, err)
		_, err = metriccrypto.LoadPrivateKey(publicPath)
		require.Error(t, err)
	})
}

func testPrivateKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	testKeyOnce.Do(func() {
		testKey, testKeyErr = rsa.GenerateKey(rand.Reader, 2048)
	})
	require.NoError(t, testKeyErr)
	return testKey
}

func writePEMFile(t *testing.T, blockType string, der []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}
