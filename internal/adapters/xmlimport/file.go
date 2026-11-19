package xmlimport

import (
	"context"
	"errors"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"os"
)

type FileReader struct{}

func (FileReader) ReadPatients(ctx context.Context, name, zone string) ([]domain.Patient, error) {
	f, e := os.Open(name)
	if e != nil {
		return nil, errors.New("Не удалось открыть выбранный XML-файл.")
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > MaxFileBytes {
		return nil, errors.New("Выберите обычный XML-файл размером до 8 MiB.")
	}
	return Parse(ctx, f, zone)
}
