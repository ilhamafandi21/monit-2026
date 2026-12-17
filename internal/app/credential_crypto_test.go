package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCredentialCipherPersistsKeyAndEncryptsPasswords(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "data", "ssh-password.key")
	first, err := newCredentialCipher(keyPath)
	if err != nil {
		t.Fatal(err)
	}

	password := "secret-password"
	encrypted, err := first.encrypt(password)
	if err != nil {
		t.Fatal(err)
	}
	if string(encrypted) == password {
		t.Fatal("password was stored without encryption")
	}

	second, err := newCredentialCipher(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := second.decrypt(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != password {
		t.Fatalf("decrypted password = %q, want original password", decrypted)
	}

	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("encryption key was not persisted: %v", err)
	}
}

func TestCredentialCipherRejectsWrongKey(t *testing.T) {
	dir := t.TempDir()
	first, err := newCredentialCipher(filepath.Join(dir, "first.key"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := newCredentialCipher(filepath.Join(dir, "second.key"))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := first.encrypt("secret-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.decrypt(encrypted); err == nil {
		t.Fatal("decryption with the wrong key unexpectedly succeeded")
	}
}
