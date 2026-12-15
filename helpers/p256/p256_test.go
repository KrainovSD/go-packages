package p256

import (
	"bytes"
	"testing"
)

func TestNewKeys(t *testing.T) {
	var privateKey, publicKey, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(privateKey) != 32 {
		t.Errorf("expected 32 byte private key, got %d", len(privateKey))
	}
	if len(publicKey) != 65 {
		t.Errorf("expected 65 byte public key, got %d", len(publicKey))
	}
	var privateKey2, _, _ = NewKeys()
	if bytes.Equal(privateKey, privateKey2) {
		t.Error("expected unique keys")
	}
}

func TestNewPublic(t *testing.T) {
	var private, public, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var derived, derivedErr = NewPublic(private)
	if derivedErr != nil {
		t.Fatalf("unexpected error: %v", derivedErr)
	}
	if !bytes.Equal(derived, public) {
		t.Errorf("expected derived public key %q, got %q", public, derived)
	}
	if _, err = NewPublic([]byte("c2hvcnQ=")); err == nil {
		t.Error("expected error on invalid key length")
	}
}

func TestEncryptDecryptRoundtrip(t *testing.T) {
	var private, public, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var message = []byte("secret message with unicode привет")
	var encrypted, encryptErr = Encrypt(message, public)
	if encryptErr != nil {
		t.Fatalf("unexpected error: %v", encryptErr)
	}
	if len(encrypted) != 125+len(message) {
		t.Errorf("expected %d bytes (65 ephemeral + 32 salt + 12 nonce + 16 gcm tag + payload), got %d", 125+len(message), len(encrypted))
	}
	var decrypted, decryptErr = Decrypt(encrypted, private)
	if decryptErr != nil {
		t.Fatalf("unexpected error: %v", decryptErr)
	}
	if !bytes.Equal(decrypted, message) {
		t.Errorf("expected %q, got %q", message, decrypted)
	}
}

func TestDecryptWithWrongKey(t *testing.T) {
	var _, public1, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var private2, _, keyErr = NewKeys()
	if keyErr != nil {
		t.Fatalf("unexpected error: %v", keyErr)
	}
	var encrypted, encryptErr = Encrypt([]byte("message"), public1)
	if encryptErr != nil {
		t.Fatalf("unexpected error: %v", encryptErr)
	}
	if _, err = Decrypt(encrypted, private2); err == nil {
		t.Error("expected error on wrong private key")
	}
}

func TestDecryptTamperedContent(t *testing.T) {
	var private, public, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var encrypted, encryptErr = Encrypt([]byte("message"), public)
	if encryptErr != nil {
		t.Fatalf("unexpected error: %v", encryptErr)
	}
	var tampered = append([]byte{}, encrypted...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err = Decrypt(tampered, private); err == nil {
		t.Error("expected error on tampered content")
	}
}

func TestEncryptInvalidPublicKey(t *testing.T) {
	if _, err := Encrypt([]byte("message"), []byte("garbage")); err == nil {
		t.Error("expected error on invalid public key")
	}
}

func TestDecryptShortContent(t *testing.T) {
	var private, _, err = NewKeys()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, size := range []int{0, 1, 65, 97, 108} {
		if _, err = Decrypt(make([]byte, size), private); err == nil {
			t.Errorf("expected error on %d byte content", size)
		}
	}
}
