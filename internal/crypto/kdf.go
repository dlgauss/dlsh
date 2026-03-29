// Package crypto provides AES-256-GCM encryption and Argon2id key derivation
// for securing the dlsh database at rest.
package crypto

import (
	"crypto/rand"
	"fmt"
	"os"

	"golang.org/x/crypto/argon2"
)

const (
	ArgonTime    = 3
	ArgonMemory  = 64 * 1024 // 64 MB in KiB
	ArgonThreads = 2
	ArgonKeyLen  = 32
	SaltLen      = 16
)

func GenerateSalt() ([]byte, error) {
	salt := make([]byte, SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	return salt, nil
}

func DeriveKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, ArgonTime, ArgonMemory, ArgonThreads, ArgonKeyLen)
}

func LoadSalt(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load salt: %w", err)
	}
	if len(data) != SaltLen {
		return nil, fmt.Errorf("load salt: invalid length %d", len(data))
	}
	return data, nil
}

func SaveSalt(path string, salt []byte) error {
	if err := os.WriteFile(path, salt, 0o600); err != nil {
		return fmt.Errorf("save salt: %w", err)
	}
	return nil
}
