package credentialstore

import (
	secretservice "github.com/zalando/go-keyring/secret_service"
)

// Exists searches Secret Service by item attributes. Unlike the dependency's
// lookup, it does not unlock the collection first, so a locked collection
// cannot raise an unlock prompt, and no value is read.
func (OS) Exists(name string) (bool, error) {
	service, err := secretservice.NewSecretService()
	if err != nil {
		return false, ErrUnavailable
	}

	items, err := service.SearchItems(service.GetLoginCollection(), map[string]string{
		"username": storageName(name),
		"service":  Service,
	})
	if err != nil {
		return false, ErrUnavailable
	}

	return len(items) != 0, nil
}
