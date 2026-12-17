package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type credentialCipher struct {
	aead cipher.AEAD
}

func newCredentialCipher(path string) (*credentialCipher, error) {
	if path == "" {
		path = "ssh-password.key"
	}
	key, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read SSH password encryption key: %w", err)
	}
	if os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, fmt.Errorf("create SSH password key directory: %w", err)
		}
		key = make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, key); err != nil {
			return nil, fmt.Errorf("generate SSH password encryption key: %w", err)
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			if !os.IsExist(err) {
				return nil, fmt.Errorf("create SSH password encryption key: %w", err)
			}
			key, err = os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("read SSH password encryption key: %w", err)
			}
		} else {
			if _, err := file.Write(key); err != nil {
				file.Close()
				return nil, fmt.Errorf("write SSH password encryption key: %w", err)
			}
			if err := file.Close(); err != nil {
				return nil, fmt.Errorf("close SSH password encryption key: %w", err)
			}
		}
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("SSH password encryption key must contain exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize SSH password encryption: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize SSH password encryption: %w", err)
	}
	return &credentialCipher{aead: aead}, nil
}

func (c *credentialCipher) encrypt(password string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate SSH password nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, []byte(password), nil), nil
}

func (c *credentialCipher) decrypt(value []byte) (string, error) {
	nonceSize := c.aead.NonceSize()
	if len(value) < nonceSize {
		return "", fmt.Errorf("encrypted SSH password is invalid")
	}
	password, err := c.aead.Open(nil, value[:nonceSize], value[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt SSH password: %w", err)
	}
	return string(password), nil
}
