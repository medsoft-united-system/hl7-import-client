//go:build !darwin

package settings

type nativeBackend struct{}

func (nativeBackend) get(string) ([]byte, error) { return nil, storageError() }
func (nativeBackend) add(string, []byte) error   { return storageError() }
func (nativeBackend) remove(string) error        { return storageError() }
