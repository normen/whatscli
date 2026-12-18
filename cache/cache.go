package cache

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/scrypt"
)

const service = "whatscli-message-cache"

type KeyStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type systemKeys struct{}

func (systemKeys) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}
func (systemKeys) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}
func (systemKeys) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

func SystemKeys() KeyStore { return systemKeys{} }

func RemoveKey(header Header, keys KeyStore) error {
	if !header.Encrypted {
		return nil
	}
	if err := keys.Delete(service, header.KeyID); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

type Header struct {
	Version    int    `json:"version"`
	Encrypted  bool   `json:"encrypted"`
	Passphrase bool   `json:"passphrase"`
	KeyID      string `json:"key_id,omitempty"`
	Salt       []byte `json:"salt,omitempty"`
}

type envelope struct {
	Header Header `json:"header"`
	Nonce  []byte `json:"nonce,omitempty"`
	Data   []byte `json:"data"`
}

type File struct {
	path   string
	header Header
	aead   cipher.AEAD
	keys   KeyStore
	mu     sync.Mutex
}

func readEnvelope(path string) (envelope, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return envelope{}, err
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return envelope{}, fmt.Errorf("invalid cache file: %w", err)
	}
	if env.Header.Version != 1 || env.Data == nil {
		return envelope{}, errors.New("unsupported or incomplete cache file")
	}
	if env.Header.Encrypted {
		id, err := hex.DecodeString(env.Header.KeyID)
		if err != nil || len(id) != 16 || len(env.Header.Salt) != 16 {
			return envelope{}, errors.New("invalid encrypted cache header")
		}
	} else if env.Header.Passphrase || env.Header.KeyID != "" || len(env.Header.Salt) != 0 || len(env.Nonce) != 0 {
		return envelope{}, errors.New("invalid unencrypted cache header")
	}
	return env, nil
}

func Inspect(path string) (Header, error) {
	env, err := readEnvelope(path)
	return env.Header, err
}

func makeAEAD(header Header, password string, keys KeyStore) (cipher.AEAD, error) {
	if header.Passphrase && password == "" {
		return nil, errors.New("cache passphrase is required")
	}
	encoded, err := keys.Get(service, header.KeyID)
	if err != nil {
		return nil, fmt.Errorf("cannot access cache key in OS credential store: %w", err)
	}
	master, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(master) != 32 {
		return nil, errors.New("invalid cache key in OS credential store")
	}
	material := master
	if header.Passphrase {
		derived, err := scrypt.Key([]byte(password), header.Salt, 32768, 8, 1, 32)
		if err != nil {
			return nil, fmt.Errorf("cannot derive cache passphrase key: %w", err)
		}
		material = append(material, derived...)
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, material, header.Salt, []byte(service)), key); err != nil {
		return nil, fmt.Errorf("cannot derive cache key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func Create(path string, encrypted bool, password string, keys KeyStore, initial []byte) (*File, error) {
	if !encrypted && password != "" {
		return nil, errors.New("passphrase requires an encrypted cache")
	}
	header := Header{Version: 1, Encrypted: encrypted, Passphrase: password != ""}
	file := &File{path: path, header: header, keys: keys}
	if encrypted {
		id := make([]byte, 16)
		salt := make([]byte, 16)
		master := make([]byte, 32)
		for _, data := range [][]byte{id, salt, master} {
			if _, err := rand.Read(data); err != nil {
				return nil, fmt.Errorf("cannot generate cache key: %w", err)
			}
		}
		file.header.KeyID = hex.EncodeToString(id)
		file.header.Salt = salt
		if err := keys.Set(service, file.header.KeyID, base64.StdEncoding.EncodeToString(master)); err != nil {
			return nil, fmt.Errorf("cannot store cache key in OS credential store: %w", err)
		}
		var err error
		file.aead, err = makeAEAD(file.header, password, keys)
		if err != nil {
			if deleteErr := keys.Delete(service, file.header.KeyID); deleteErr != nil {
				return nil, errors.Join(err, fmt.Errorf("cannot remove unused cache key: %w", deleteErr))
			}
			return nil, err
		}
	}
	data, err := file.encode(initial)
	if err == nil {
		err = writeNew(path, data)
	}
	if err != nil {
		if encrypted {
			if deleteErr := keys.Delete(service, file.header.KeyID); deleteErr != nil {
				return nil, errors.Join(err, fmt.Errorf("cannot remove unused cache key: %w", deleteErr))
			}
		}
		return nil, err
	}
	return file, nil
}

func Open(path, password string, keys KeyStore) (*File, []byte, error) {
	env, err := readEnvelope(path)
	if err != nil {
		return nil, nil, err
	}
	file := &File{path: path, header: env.Header, keys: keys}
	if !env.Header.Encrypted {
		return file, env.Data, nil
	}
	file.aead, err = makeAEAD(env.Header, password, keys)
	if err != nil {
		return nil, nil, err
	}
	if len(env.Nonce) != file.aead.NonceSize() {
		return nil, nil, errors.New("invalid cache nonce")
	}
	headerData, err := json.Marshal(env.Header)
	if err != nil {
		return nil, nil, err
	}
	data, err := file.aead.Open(nil, env.Nonce, env.Data, headerData)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot decrypt cache (wrong passphrase or damaged data): %w", err)
	}
	return file, data, nil
}

func (f *File) encode(data []byte) ([]byte, error) {
	env := envelope{Header: f.header, Data: data}
	if f.aead != nil {
		env.Nonce = make([]byte, f.aead.NonceSize())
		if _, err := rand.Read(env.Nonce); err != nil {
			return nil, err
		}
		headerData, err := json.Marshal(f.header)
		if err != nil {
			return nil, err
		}
		env.Data = f.aead.Seal(nil, env.Nonce, data, headerData)
	}
	return json.Marshal(env)
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("cannot create cache: %w", err)
	}
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return errors.Join(err, fmt.Errorf("cannot remove incomplete cache: %w", removeErr))
		}
		return fmt.Errorf("cannot write cache: %w", err)
	}
	return nil
}

func (f *File) Save(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	encoded, err := f.encode(data)
	if err != nil {
		return fmt.Errorf("cannot encode cache: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".whatscli-cache-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary cache: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err = tmp.Write(encoded); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmpPath, f.path)
	}
	if err != nil {
		if removeErr := os.Remove(tmpPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return errors.Join(err, fmt.Errorf("cannot remove temporary cache: %w", removeErr))
		}
		return fmt.Errorf("cannot save cache: %w", err)
	}
	return nil
}

func (f *File) Move(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.Rename(f.path, path); err != nil {
		return fmt.Errorf("cannot move cache: %w", err)
	}
	f.path = path
	return nil
}

func (f *File) Delete() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.Remove(f.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot delete cache: %w", err)
	}
	if err := RemoveKey(f.header, f.keys); err != nil {
		return fmt.Errorf("cannot delete cache key: %w", err)
	}
	return nil
}
