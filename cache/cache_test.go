package cache

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

type memoryKeys struct {
	values map[string]string
	err    error
}

func (k *memoryKeys) Get(_, user string) (string, error) {
	if k.err != nil {
		return "", k.err
	}
	value, ok := k.values[user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}
func (k *memoryKeys) Set(_, user, value string) error {
	if k.err != nil {
		return k.err
	}
	k.values[user] = value
	return nil
}
func (k *memoryKeys) Delete(_, user string) error {
	delete(k.values, user)
	return nil
}

func TestEncryptedCacheRoundTripAndAuthentication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	keys := &memoryKeys{values: make(map[string]string)}
	secret := []byte(`{"message":"private message"}`)
	file, err := Create(path, true, "passphrase", keys, secret)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, secret) || bytes.Contains(raw, []byte("private message")) {
		t.Fatal("encrypted cache contains plaintext")
	}
	if _, _, err := Open(path, "wrong", keys); err == nil {
		t.Fatal("wrong passphrase unlocked cache")
	}
	_, data, err := Open(path, "passphrase", keys)
	if err != nil || !bytes.Equal(data, secret) {
		t.Fatalf("cannot reopen cache: %v", err)
	}
	if err := file.Save([]byte("updated")); err != nil {
		t.Fatal(err)
	}
	_, data, err = Open(path, "passphrase", keys)
	if err != nil || string(data) != "updated" {
		t.Fatalf("cannot reopen updated cache: %v", err)
	}
	env, err := readEnvelope(path)
	if err != nil {
		t.Fatal(err)
	}
	env.Data[0] ^= 1
	tampered, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(path, "passphrase", keys); err == nil {
		t.Fatal("tampered cache was accepted")
	}
	if err := file.Delete(); err != nil {
		t.Fatal(err)
	}
	if len(keys.values) != 0 {
		t.Fatal("cache key was not removed")
	}
}

func TestCacheModesAndMissingKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	keys := &memoryKeys{values: make(map[string]string)}
	file, err := Create(path, false, "", keys, []byte("plain"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(path, "", keys); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(path, false, "", keys, []byte("overwrite")); err == nil {
		t.Fatal("existing cache was overwritten")
	}
	if err := file.Delete(); err != nil {
		t.Fatal(err)
	}
	keys.err = errors.New("keychain unavailable")
	if _, err := Create(path, true, "", keys, []byte("secret")); err == nil {
		t.Fatal("encrypted cache was created without keychain")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache unexpectedly exists: %v", err)
	}
}
