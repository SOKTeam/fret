// Package secret gère la clé de chiffrement locale (data/secret.key) et chiffre les données sensibles
// en base, comme les identifiants des comptes transporteurs et transitaires.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const keyLen = 32 // AES-256

// Box chiffre et déchiffre avec AES-256-GCM.
type Box struct {
	aead cipher.AEAD
}

// LoadOrCreate lit la clé de path, ou la génère (permissions 0600) si le fichier n'existe pas.
func LoadOrCreate(path string) (*Box, error) {
	path = filepath.Clean(path)
	key, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		key = make([]byte, keyLen)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		// O_EXCL : ne jamais écraser une clé existante, même en cas de course entre deux démarrages.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("création de la clé : %w", err)
		}
		if _, err := f.Write(key); err != nil {
			_ = f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("lecture de la clé : %w", err)
	}
	if len(key) != keyLen {
		return nil, fmt.Errorf("clé %s invalide : %d octets au lieu de %d", path, len(key), keyLen)
	}
	return New(key)
}

// New crée une boîte à partir d'une clé de 32 octets.
func New(key []byte) (*Box, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal chiffre plain ; le nonce aléatoire est placé en tête du résultat.
func (b *Box) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize(), b.aead.NonceSize()+len(plain)+b.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open déchiffre un message produit par Seal.
func (b *Box) Open(sealed []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("message chiffré trop court")
	}
	return b.aead.Open(nil, sealed[:n], sealed[n:], nil)
}
