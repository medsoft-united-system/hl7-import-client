package testsupport

import (
	"context"
	"sync"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

// MemoryCredentials is test-only; runtime must use the system credential store.
type MemoryCredentials struct {
	mu    sync.Mutex
	items map[string]domain.StoredCredential
}

func NewMemoryCredentials() *MemoryCredentials {
	return &MemoryCredentials{items: make(map[string]domain.StoredCredential)}
}
func (*MemoryCredentials) String() string   { return "[test credential store]" }
func (*MemoryCredentials) GoString() string { return "[test credential store]" }
func (s *MemoryCredentials) Get(ctx context.Context, ref string) (domain.StoredCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.StoredCredential{}, err
	}
	item, ok := s.items[ref]
	if !ok {
		return item, ports.ErrNotFound
	}
	return item, nil
}
func (s *MemoryCredentials) Put(ctx context.Context, ref string, item domain.StoredCredential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.items[ref] = item
	return nil
}
func (s *MemoryCredentials) Delete(ctx context.Context, ref string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	delete(s.items, ref)
	return nil
}
func (s *MemoryCredentials) Count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.items) }
