package settings

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type keychainBackend interface {
	get(string) ([]byte, error)
	add(string, []byte) error
	remove(string) error
}
type KeychainStore struct{ backend keychainBackend }

func NewKeychainStore() *KeychainStore { return &KeychainStore{backend: nativeBackend{}} }

type secretRecord struct {
	Binding string `json:"binding"`
	APIKey  string `json:"apiKey"`
}

func (s *KeychainStore) Get(ctx context.Context, ref string) (domain.StoredCredential, error) {
	var result domain.StoredCredential
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if !validReference(ref) {
		return result, ports.ErrNotFound
	}
	raw, err := s.backend.get(ref)
	if errors.Is(err, ports.ErrNotFound) {
		return result, ports.ErrNotFound
	}
	if err != nil {
		return result, storageError()
	}
	var record secretRecord
	if json.Unmarshal(raw, &record) != nil || record.Binding == "" || record.APIKey == "" {
		return result, storageError()
	}
	return domain.StoredCredential{Binding: record.Binding, Key: domain.NewCredential(record.APIKey)}, nil
}
func (s *KeychainStore) Put(ctx context.Context, ref string, record domain.StoredCredential) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validReference(ref) || record.Binding == "" || record.Key.Empty() {
		return storageError()
	}
	raw, err := json.Marshal(secretRecord{Binding: record.Binding, APIKey: record.Key.Value()})
	if err != nil {
		return storageError()
	}
	if s.backend.add(ref, raw) != nil {
		return storageError()
	}
	return nil
}
func (s *KeychainStore) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validReference(ref) {
		return storageError()
	}
	if s.backend.remove(ref) != nil {
		return storageError()
	}
	return nil
}
func validReference(ref string) bool {
	if len(ref) < 5 || len(ref) > 128 || ref[:4] != "key-" {
		return false
	}
	for _, r := range ref {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
