package settings

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type ProfileStore struct{ file string }

func NewProfileStore(file string) *ProfileStore { return &ProfileStore{file: file} }
func storageError() error                       { return domain.ConnectionError{Code: domain.StorageUnavailable} }

func (s *ProfileStore) Load(ctx context.Context) (domain.ConnectionProfile, error) {
	var profile domain.ConnectionProfile
	if err := ctx.Err(); err != nil {
		return profile, err
	}
	file, err := os.Open(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return profile, ports.ErrNotFound
	}
	if err != nil {
		return profile, storageError()
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return profile, storageError()
	}
	decoder := json.NewDecoder(io.LimitReader(file, 64<<10))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&profile) != nil || decoder.Decode(&extra) != io.EOF {
		return domain.ConnectionProfile{}, storageError()
	}
	return profile, nil
}

func (s *ProfileStore) Save(ctx context.Context, profile domain.ConnectionProfile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return storageError()
	}
	if err = os.MkdirAll(filepath.Dir(s.file), 0700); err != nil {
		return storageError()
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.file), ".profile-*")
	if err != nil {
		return storageError()
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = tmp.Write(raw); err != nil {
		return storageError()
	}
	if err = tmp.Sync(); err != nil {
		return storageError()
	}
	if err = tmp.Close(); err != nil {
		return storageError()
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), s.file); err != nil {
		return storageError()
	}
	return nil
}
