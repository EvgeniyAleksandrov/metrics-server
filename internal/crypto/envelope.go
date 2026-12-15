package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	HeaderPayloadEncoding = "X-Payload-Encoding"

	envelopeMagic = "GMK1"
	aesKeySize    = 32
	gcmNonceSize  = 12
	gcmTagSize    = 16
	headerFixed   = len(envelopeMagic) + 2
	minEnvelope   = headerFixed + gcmNonceSize + gcmTagSize
	maxWrappedKey = 1<<16 - 1
)

var ErrNotEnvelope = errors.New("message is not a GMK1 envelope")

func Encrypt(publicKey *rsa.PublicKey, plaintext []byte) ([]byte, error) {
	if publicKey == nil {
		return nil, errors.New("encrypt: public key is nil")
	}

	cek := make([]byte, aesKeySize)
	if _, err := rand.Read(cek); err != nil {
		return nil, fmt.Errorf("encrypt: generate AES key: %w", err)
	}

	wrappedKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, publicKey, cek, nil)
	if err != nil {
		return nil, fmt.Errorf("encrypt: wrap AES key: %w", err)
	}
	if len(wrappedKey) > maxWrappedKey {
		return nil, fmt.Errorf("encrypt: wrapped key is too large: %d bytes", len(wrappedKey))
	}

	aead, err := newAEAD(cek)
	if err != nil {
		return nil, fmt.Errorf("encrypt: %w", err)
	}

	nonce := make([]byte, gcmNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("encrypt: generate nonce: %w", err)
	}

	header := make([]byte, 0, headerFixed+len(wrappedKey)+gcmNonceSize)
	header = append(header, envelopeMagic...)
	header = binary.BigEndian.AppendUint16(header, uint16(len(wrappedKey)))
	header = append(header, wrappedKey...)
	header = append(header, nonce...)

	ciphertext := aead.Seal(nil, nonce, plaintext, header)
	return append(header, ciphertext...), nil
}

func Decrypt(privateKey *rsa.PrivateKey, envelope []byte) ([]byte, error) {
	if privateKey == nil {
		return nil, errors.New("decrypt: private key is nil")
	}
	if !isEnvelope(envelope) {
		return nil, ErrNotEnvelope
	}

	wrappedKeyLen := int(binary.BigEndian.Uint16(envelope[len(envelopeMagic):headerFixed]))
	headerLen := headerFixed + wrappedKeyLen + gcmNonceSize
	if wrappedKeyLen == 0 || len(envelope) < headerLen+gcmTagSize {
		return nil, fmt.Errorf("decrypt: malformed envelope of %d bytes", len(envelope))
	}

	header := envelope[:headerLen]
	wrappedKey := envelope[headerFixed : headerFixed+wrappedKeyLen]
	nonce := envelope[headerFixed+wrappedKeyLen : headerLen]
	ciphertext := envelope[headerLen:]

	cek, err := rsa.DecryptOAEP(sha256.New(), nil, privateKey, wrappedKey, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt: unwrap AES key: %w", err)
	}

	aead, err := newAEAD(cek)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	plaintext, err := aead.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, fmt.Errorf("decrypt: authenticate and decrypt: %w", err)
	}
	return plaintext, nil
}

func isEnvelope(data []byte) bool {
	return len(data) >= minEnvelope && string(data[:len(envelopeMagic)]) == envelopeMagic
}

func newAEAD(cek []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	return aead, nil
}
