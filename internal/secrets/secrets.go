package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nodemode-dev/formsocial/internal/store"
)

type Box struct {
	aead cipher.AEAD
	st   *store.Store
}

const keyBytes = 32

func loadKey(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		if len(raw) != keyBytes {
			return nil, fmt.Errorf("key file %s must hold exactly %d bytes", path, keyBytes)
		}
		return raw, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, keyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func Open(keyFile string, st *store.Store) (*Box, error) {
	key, err := loadKey(keyFile)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, st: st}, nil
}

func (b *Box) Put(ctx context.Context, name, value string) error {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(value), []byte(name))
	_, err := b.st.Write.ExecContext(ctx, `INSERT INTO secrets (name, box, updated_at) VALUES (?, ?, ?) ON CONFLICT(name) DO UPDATE SET box = excluded.box, updated_at = excluded.updated_at`, name, sealed, store.Now())
	return err
}

func (b *Box) Get(ctx context.Context, name string) (string, bool, error) {
	var sealed []byte
	err := b.st.Read.QueryRowContext(ctx, `SELECT box FROM secrets WHERE name = ?`, name).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	size := b.aead.NonceSize()
	if len(sealed) < size {
		return "", false, fmt.Errorf("secret %s is damaged", name)
	}
	plain, err := b.aead.Open(nil, sealed[:size], sealed[size:], []byte(name))
	if err != nil {
		return "", false, fmt.Errorf("secret %s cannot be opened with this key file", name)
	}
	return string(plain), true, nil
}

func (b *Box) Delete(ctx context.Context, name string) error {
	_, err := b.st.Write.ExecContext(ctx, `DELETE FROM secrets WHERE name = ?`, name)
	return err
}
