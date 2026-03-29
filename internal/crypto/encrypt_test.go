package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func testKey() []byte {
	salt := make([]byte, SaltLen)
	return DeriveKey("test-password", salt)
}

func TestEncryptDecrypt(t *testing.T) {
	key := testKey()
	plaintext := []byte("hello, dlsh!")

	ciphertext, err := Encrypt(plaintext, key)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(plaintext, ciphertext) {
		t.Fatal("ciphertext should differ from plaintext")
	}

	decrypted, err := Decrypt(ciphertext, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plaintext, decrypted) {
		t.Fatalf("expected %q, got %q", plaintext, decrypted)
	}
}

func TestDecryptWrongKey(t *testing.T) {
	key := testKey()
	plaintext := []byte("secret data")

	ciphertext, err := Encrypt(plaintext, key)
	if err != nil {
		t.Fatal(err)
	}

	wrongKey := DeriveKey("wrong-password", make([]byte, SaltLen))
	_, err = Decrypt(ciphertext, wrongKey)
	if !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed, got %v", err)
	}
}

func TestEncryptDifferentNonce(t *testing.T) {
	key := testKey()
	plaintext := []byte("same input")

	ct1, _ := Encrypt(plaintext, key)
	ct2, _ := Encrypt(plaintext, key)

	if bytes.Equal(ct1, ct2) {
		t.Fatal("encrypting same plaintext twice should produce different ciphertext")
	}
}

func TestDecryptTooShort(t *testing.T) {
	key := testKey()
	_, err := Decrypt([]byte{1, 2, 3}, key)
	if !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for short input, got %v", err)
	}
}

func TestEncryptEmpty(t *testing.T) {
	key := testKey()
	ciphertext, err := Encrypt([]byte{}, key)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := Decrypt(ciphertext, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(decrypted) != 0 {
		t.Fatalf("expected empty plaintext, got %d bytes", len(decrypted))
	}
}
