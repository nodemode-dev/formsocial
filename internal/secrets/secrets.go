package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"

	"github.com/nodemode-dev/formsocial/internal/formsecrets"
	"github.com/nodemode-dev/formsocial/internal/store"
)

const keyBytes = 32

type Box struct {
	keys  *formsecrets.Store
	st    *store.Store
	mu    sync.Mutex
	stuck map[string]string
}

func (b *Box) Where() map[string]string { return b.keys.Where() }

func (b *Box) Keys() *formsecrets.Store { return b.keys }

func Open(ctx context.Context, keys *formsecrets.Store, st *store.Store, legacyKeyFile string, log *slog.Logger) (*Box, error) {
	if keys == nil {
		return nil, errors.New("the key store is not open")
	}
	b := &Box{keys: keys, st: st, stuck: map[string]string{}}
	if err := b.migrate(ctx, st, legacyKeyFile, log); err != nil {
		return nil, err
	}
	return b, nil
}

type legacyRow struct {
	name string
	box  []byte
}

func (b *Box) migrate(ctx context.Context, st *store.Store, legacyKeyFile string, log *slog.Logger) error {
	rows, err := st.Read.QueryContext(ctx, `SELECT name, box FROM secrets`)
	if err != nil {
		return err
	}
	var found []legacyRow
	for rows.Next() {
		var r legacyRow
		if err := rows.Scan(&r.name, &r.box); err != nil {
			rows.Close()
			return err
		}
		found = append(found, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(found) == 0 {
		removeLegacyKey(legacyKeyFile, log)
		return nil
	}
	sealed, why := legacyAEAD(legacyKeyFile)
	left := 0
	for _, r := range found {
		if sealed == nil {
			b.stuck[r.name] = why
			left++
			continue
		}
		size := sealed.NonceSize()
		if len(r.box) < size {
			b.stuck[r.name] = "it is damaged in the database"
			left++
			continue
		}
		plain, err := sealed.Open(nil, r.box[:size], r.box[size:], []byte(r.name))
		if err != nil {
			b.stuck[r.name] = "it does not open with " + legacyKeyFile
			left++
			continue
		}
		if _, err := b.keys.MigratePlain(r.name, string(plain)); err != nil {
			b.stuck[r.name] = err.Error()
			left++
			continue
		}
		if _, err := st.Write.ExecContext(ctx, `DELETE FROM secrets WHERE name = ?`, r.name); err != nil {
			log.Warn("a secret was moved to the key store, but its old copy is still in the database", "name", r.name, "err", err)
			left++
		}
	}
	if left > 0 {
		names := make([]string, 0, len(b.stuck))
		for n := range b.stuck {
			names = append(names, n)
		}
		sort.Strings(names)
		log.Warn("some stored secrets could not be moved to the key store; they are kept where they were and reported when used", "names", names)
		return nil
	}
	log.Info("stored secrets moved to the key store", "count", len(found), "where", b.keys.Where()["backend"])
	removeLegacyKey(legacyKeyFile, log)
	return nil
}

func legacyAEAD(path string) (cipher.AEAD, string) {
	if path == "" {
		return nil, "the old key file is not known"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "the old key file " + path + " cannot be read"
	}
	if len(raw) != keyBytes {
		return nil, "the old key file " + path + " is not a 32-byte key"
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, "the old key file " + path + " cannot be used"
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, "the old key file " + path + " cannot be used"
	}
	return gcm, ""
}

func removeLegacyKey(path string, log *slog.Logger) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err == nil {
		log.Info("the old key file is no longer needed and was removed", "path", path)
	}
}

func (b *Box) stuckErr(name string) error {
	b.mu.Lock()
	why, ok := b.stuck[name]
	b.mu.Unlock()
	if !ok {
		return nil
	}
	return fmt.Errorf("the stored secret %s could not be opened (%s); enter it again to replace it", name, why)
}

func (b *Box) settle(ctx context.Context, name string) {
	b.mu.Lock()
	_, was := b.stuck[name]
	delete(b.stuck, name)
	b.mu.Unlock()
	if was {
		_, _ = b.st.Write.ExecContext(ctx, `DELETE FROM secrets WHERE name = ?`, name)
	}
}

func (b *Box) Put(ctx context.Context, name, value string) error {
	if err := b.keys.Set(name, value); err != nil {
		return err
	}
	b.settle(ctx, name)
	return nil
}

func (b *Box) Get(_ context.Context, name string) (string, bool, error) {
	v, ok, err := b.keys.Get(name)
	if err != nil {
		return "", false, err
	}
	if !ok {
		if err := b.stuckErr(name); err != nil {
			return "", false, err
		}
	}
	return v, ok, nil
}

func (b *Box) Known(_ context.Context, name string) (bool, string, error) {
	ok, end, err := b.keys.Known(name)
	if err == nil && !ok {
		err = b.stuckErr(name)
	}
	return ok, end, err
}

func (b *Box) Delete(ctx context.Context, name string) error {
	if err := b.keys.Delete(name); err != nil {
		return err
	}
	b.settle(ctx, name)
	return nil
}
