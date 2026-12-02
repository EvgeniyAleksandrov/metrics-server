package hash

import (
	"crypto/hmac"
	"crypto/sha256"
)

// SHA256 вычисляет HMAC-SHA256 для данных с использованием заданного ключа.
type SHA256 struct {
	key []byte
}

// NewSHA256 создаёт HMAC-хешер и паникует при пустом ключе.
func NewSHA256(key string) *SHA256 {
	if key == "" {
		panic("Set empty key for sha256 hasher")
	}

	return &SHA256{
		key: []byte(key),
	}
}

// MakeHash возвращает HMAC-SHA256 переданных данных.
func (s *SHA256) MakeHash(data []byte) []byte {
	hasher := hmac.New(sha256.New, s.key)
	hasher.Write(data)
	return hasher.Sum(nil)
}
