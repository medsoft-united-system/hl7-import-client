//go:build darwin

package settings

import (
	"errors"

	keychain "github.com/keybase/go-keychain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

const keychainService = "org.medsoft.hl7-import-client.apikey"

type nativeBackend struct{}

func keychainItem(ref string) keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(keychainService)
	item.SetAccount(ref)
	return item
}
func (nativeBackend) get(ref string) ([]byte, error) {
	item := keychainItem(ref)
	item.SetMatchLimit(keychain.MatchLimitOne)
	item.SetReturnData(true)
	results, err := keychain.QueryItem(item)
	if errors.Is(err, keychain.ErrorItemNotFound) || err == nil && len(results) == 0 {
		return nil, ports.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return results[0].Data, nil
}
func (nativeBackend) add(ref string, data []byte) error {
	item := keychainItem(ref)
	item.SetLabel("HL7 Import Client API key")
	item.SetData(data)
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	item.SetSynchronizable(keychain.SynchronizableNo)
	return keychain.AddItem(item)
}
func (nativeBackend) remove(ref string) error {
	err := keychain.DeleteItem(keychainItem(ref))
	if errors.Is(err, keychain.ErrorItemNotFound) {
		return nil
	}
	return err
}
