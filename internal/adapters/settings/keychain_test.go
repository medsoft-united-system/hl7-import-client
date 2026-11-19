package settings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type memoryBackend struct {
	data map[string][]byte
	fail bool
}

func (b *memoryBackend) get(ref string) ([]byte, error) {
	if b.fail {
		return nil, errors.New("private backend detail")
	}
	v, ok := b.data[ref]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return v, nil
}
func (b *memoryBackend) add(ref string, v []byte) error {
	if b.fail {
		return errors.New("private backend detail")
	}
	b.data[ref] = v
	return nil
}
func (b *memoryBackend) remove(ref string) error { delete(b.data, ref); return nil }

func TestKeychainRecordUsesExplicitSecretDTOAndSafeErrors(t *testing.T) {
	b := &memoryBackend{data: map[string][]byte{}}
	s := &KeychainStore{backend: b}
	record := domain.StoredCredential{Binding: "profile-binding", Key: domain.NewCredential("private-api-key")}
	if err := s.Put(context.Background(), "key-test", record); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(context.Background(), "key-test")
	if err != nil || got.Binding != record.Binding || got.Key.Value() != record.Key.Value() {
		t.Fatal("credential did not round trip")
	}
	b.fail = true
	_, err = s.Get(context.Background(), "key-test")
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("backend error reflected")
	}
	if err = s.Delete(context.Background(), "key-test"); err != nil {
		t.Fatal(err)
	}
}
