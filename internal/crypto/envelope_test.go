package crypto_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"fmt"
	"testing"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/stretchr/testify/require"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	privateKey := testPrivateKey(t)

	for _, size := range []int{0, 1, 100, 190, 191, 1024, 64 * 1024, 1024 * 1024} {
		t.Run(stringSize(size), func(t *testing.T) {
			plaintext := make([]byte, size)
			_, err := rand.Read(plaintext)
			require.NoError(t, err)

			envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, plaintext)
			require.NoError(t, err)
			require.Greater(t, len(envelope), len(plaintext))

			decrypted, err := metriccrypto.Decrypt(privateKey, envelope)
			require.NoError(t, err)
			require.True(t, bytes.Equal(plaintext, decrypted))
		})
	}
}

func TestEncryptProducesUniqueEnvelopes(t *testing.T) {
	privateKey := testPrivateKey(t)
	plaintext := []byte("same payload")

	first, err := metriccrypto.Encrypt(&privateKey.PublicKey, plaintext)
	require.NoError(t, err)
	second, err := metriccrypto.Encrypt(&privateKey.PublicKey, plaintext)
	require.NoError(t, err)

	require.NotEqual(t, first, second)
	for _, envelope := range [][]byte{first, second} {
		decrypted, err := metriccrypto.Decrypt(privateKey, envelope)
		require.NoError(t, err)
		require.Equal(t, plaintext, decrypted)
	}
}

func TestEncryptUsesGMK1Layout(t *testing.T) {
	privateKey := testPrivateKey(t)
	plaintext := []byte("layout")

	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, plaintext)
	require.NoError(t, err)

	const (
		headerFixed = 6
		nonceSize   = 12
		tagSize     = 16
		wrappedSize = 256
	)

	require.Equal(t, "GMK1", string(envelope[:4]))
	require.Equal(t, wrappedSize, int(binary.BigEndian.Uint16(envelope[4:6])))
	require.Len(t, envelope, headerFixed+wrappedSize+nonceSize+len(plaintext)+tagSize)

	headerLen := headerFixed + wrappedSize + nonceSize
	require.Len(t, envelope[headerFixed:headerFixed+wrappedSize], wrappedSize)
	require.Len(t, envelope[headerFixed+wrappedSize:headerLen], nonceSize)
	require.Len(t, envelope[headerLen:], len(plaintext)+tagSize)
}

func TestDecryptRejectsNonEnvelopes(t *testing.T) {
	privateKey := testPrivateKey(t)

	tests := map[string][]byte{
		"nil":           nil,
		"empty":         {},
		"plain JSON":    []byte(`{"id":"gauge"}`),
		"wrong magic":   append([]byte("XXXX"), make([]byte, 64)...),
		"magic only":    []byte("GMK1"),
		"below minimum": append([]byte("GMK1"), make([]byte, 20)...),
	}

	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			decrypted, err := metriccrypto.Decrypt(privateKey, data)
			require.ErrorIs(t, err, metriccrypto.ErrNotEnvelope)
			require.Nil(t, decrypted)
		})
	}
}

func TestDecryptRejectsTampering(t *testing.T) {
	privateKey := testPrivateKey(t)
	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, []byte("payload"))
	require.NoError(t, err)

	wrappedLen := int(binary.BigEndian.Uint16(envelope[4:6]))
	nonceStart := 6 + wrappedLen
	mutated := func(index int) []byte {
		result := bytes.Clone(envelope)
		result[index] ^= 0xff
		return result
	}

	zeroLength := bytes.Clone(envelope)
	zeroLength[4], zeroLength[5] = 0, 0
	badLength := bytes.Clone(envelope)
	badLength[4], badLength[5] = 0xff, 0xff

	tests := map[string][]byte{
		"wrapped key":        mutated(16),
		"nonce":              mutated(nonceStart + 3),
		"ciphertext or tag":  mutated(len(envelope) - 1),
		"truncated":          envelope[:len(envelope)-1],
		"zero key length":    zeroLength,
		"invalid key length": badLength,
	}

	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			decrypted, err := metriccrypto.Decrypt(privateKey, data)
			require.Error(t, err)
			require.NotErrorIs(t, err, metriccrypto.ErrNotEnvelope)
			require.Nil(t, decrypted)
		})
	}
}

func TestDecryptRejectsWrongKey(t *testing.T) {
	privateKey := testPrivateKey(t)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, []byte("payload"))
	require.NoError(t, err)
	decrypted, err := metriccrypto.Decrypt(otherKey, envelope)
	require.Error(t, err)
	require.Nil(t, decrypted)
}

func TestEncryptDecryptNilKeys(t *testing.T) {
	_, err := metriccrypto.Encrypt(nil, []byte("payload"))
	require.Error(t, err)
	_, err = metriccrypto.Decrypt(nil, []byte("payload"))
	require.Error(t, err)
}

func stringSize(size int) string {
	return fmt.Sprintf("size_%d", size)
}
