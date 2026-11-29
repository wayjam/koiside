package server

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"

	"koiside/pkg/account"
)

const maxSessionBytes = 256 << 10

var sessionVaultContext = []byte("koiside developer session v1")

// SessionVault stores a transferred Apple developer session under a server-only key.
type SessionVault struct {
	path    string
	aead    cipher.AEAD
	present atomic.Bool
}

// OpenSessionVault accepts a 32-byte hex key and checks any existing ciphertext.
func OpenSessionVault(path, keyHex string) (*SessionVault, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return nil, errors.New("session vault key must be 32 bytes encoded as hex")
	}
	block, err := aes.NewCipher(key)
	clear(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	v := &SessionVault{path: path, aead: aead}
	if _, err := v.load(); err == nil {
		v.present.Store(true)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return v, nil
}

func (v *SessionVault) load() (account.DeveloperSessionTransfer, error) {
	var session account.DeveloperSessionTransfer
	file, err := os.Open(v.path)
	if err != nil {
		return session, err
	}
	defer file.Close()
	limit := int64(maxSessionBytes + v.aead.Overhead())
	sealed, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return session, err
	}
	if int64(len(sealed)) > limit {
		return session, errors.New("session vault contents exceed size limit")
	}
	data, err := v.aead.Open(nil, nil, sealed, sessionVaultContext)
	if err != nil {
		return session, errors.New("cannot decrypt the session vault")
	}
	defer clear(data)
	err = json.Unmarshal(data, &session)
	return session, err
}

func (v *SessionVault) save(session account.DeveloperSessionTransfer) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	defer clear(data)
	if len(data) > maxSessionBytes {
		return errors.New("session vault contents exceed size limit")
	}
	sealed := v.aead.Seal(nil, nil, data, sessionVaultContext)
	file, err := os.CreateTemp(filepath.Dir(v.path), ".koiside-session-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(sealed); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), v.path); err != nil {
		return err
	}
	v.present.Store(true)
	return nil
}
