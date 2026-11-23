package credentialstore

import (
	secretservice "github.com/zalando/go-keyring/secret_service"
)

// Exists searches Secret Service by item attributes. Unlike the dependency's
// lookup, it does not unlock the collection first, so a locked collection
// cannot raise an unlock prompt, and no value is read. The specification does
// not promise that a locked collection returns its items, so an empty result
// counts as absence only while the collection is unlocked.
func (OS) Exists(name string) (bool, error) {
	service, err := secretservice.NewSecretService()
	if err != nil {
		return false, ErrUnavailable
	}

	collection := service.GetLoginCollection()

	items, err := service.SearchItems(collection, map[string]string{
		"username": storageName(name),
		"service":  Service,
	})
	if err != nil {
		return false, ErrUnavailable
	}

	if len(items) != 0 {
		return true, nil
	}

	locked, err := collection.GetProperty("org.freedesktop.Secret.Collection.Locked")
	if err != nil {
		return false, ErrUnavailable
	}

	if isLocked, ok := locked.Value().(bool); !ok || isLocked {
		return false, ErrUnavailable
	}

	return false, nil
}
