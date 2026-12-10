package host

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var secretName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// Secrets keeps per-worker secrets encrypted at rest (AES-256-GCM) in
// <Root>/.data/<worker>/secrets.json, written atomically. Values never leave the host
// except as text bindings in the worker's generated config (0600, removed after load).
type Secrets struct {
	Root string // the host's Root
	gcm  cipher.AEAD
	mu   sync.Mutex
}

// NewSecrets takes a 32-byte key. Production passes one from a Kubernetes Secret; for
// local use LoadOrCreateKey makes a key file next to the data.
func NewSecrets(root string, key []byte) (*Secrets, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	return &Secrets{Root: root, gcm: gcm}, nil
}

// LoadOrCreateKey reads <root>/.data/secret.key or creates it (0600). Local development
// only: a key that sits beside the secrets protects nothing against a disk copy.
func LoadOrCreateKey(root string) ([]byte, error) {
	path := filepath.Join(root, ".data", "secret.key")
	if b, err := os.ReadFile(path); err == nil {
		return base64.StdEncoding.DecodeString(string(b))
	}
	key := make([]byte, 32)
	rand.Read(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return key, os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)), 0o600)
}

func (s *Secrets) path(worker string) string {
	return filepath.Join(s.Root, ".data", worker, "secrets.json")
}

func (s *Secrets) read(worker string) (map[string]string, error) {
	m := map[string]string{}
	b, err := os.ReadFile(s.path(worker))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	return m, json.Unmarshal(b, &m)
}

func (s *Secrets) write(worker string, m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.path(worker)), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(m)
	tmp := s.path(worker) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(worker))
}

// Put stores one secret.
func (s *Secrets) Put(worker, name, value string) error {
	if !secretName.MatchString(name) || strings.HasPrefix(name, "__") {
		return errors.New("secret names are letters, digits and _, not starting with a digit")
	}
	if len(value) > 5120 {
		return errors.New("secret values are limited to 5 KiB")
	}
	return s.put(worker, name, value)
}

// PutReserved stores a platform-owned value under a "__" name: it is never listed and never becomes a binding by itself.
func (s *Secrets) PutReserved(worker, name, value string) error {
	if !strings.HasPrefix(name, "__") {
		return errors.New("reserved names start with __")
	}
	return s.put(worker, name, value)
}

func (s *Secrets) put(worker, name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read(worker)
	if err != nil {
		return err
	}
	nonce := make([]byte, s.gcm.NonceSize())
	rand.Read(nonce)
	// the name is authenticated data: a value cannot be moved under another name
	m[name] = base64.StdEncoding.EncodeToString(s.gcm.Seal(nonce, nonce, []byte(value), []byte(worker+"/"+name)))
	return s.write(worker, m)
}

// PutHyperdrive stores a Hyperdrive connection string for a binding. It is kept like a
// secret but under a reserved name, so it never becomes an env binding or shows in listings.
func (s *Secrets) PutHyperdrive(worker, binding, conn string) error {
	if !secretName.MatchString(binding) {
		return errors.New("bad binding name")
	}
	return s.put(worker, "__hd_"+binding, conn)
}

// DeleteHyperdrive forgets a stored connection string.
func (s *Secrets) DeleteHyperdrive(worker, binding string) error {
	return s.Delete(worker, "__hd_"+binding)
}

// Delete removes one secret (no error if absent).
func (s *Secrets) Delete(worker, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read(worker)
	if err != nil {
		return err
	}
	delete(m, name)
	return s.write(worker, m)
}

// Names lists secret names, never values.
func (s *Secrets) Names(worker string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read(worker)
	names := make([]string, 0, len(m))
	for k := range m {
		if !strings.HasPrefix(k, "__") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names, err
}

// All decrypts every secret of a worker, for its text bindings.
func (s *Secrets) All(worker string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, _ := s.read(worker)
	out := map[string]string{}
	for k, v := range m {
		raw, err := base64.StdEncoding.DecodeString(v)
		if err != nil || len(raw) < s.gcm.NonceSize() {
			continue
		}
		pt, err := s.gcm.Open(nil, raw[:s.gcm.NonceSize()], raw[s.gcm.NonceSize():], []byte(worker+"/"+k))
		if err == nil {
			out[k] = string(pt)
		}
	}
	return out
}
