// Package credentialstore keeps named credentials in the current user's OS store.
package credentialstore

import (
	"encoding/base64"
	"errors"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zalando/go-keyring"
)

// Service is independent of checkout, client and executable location.
const Service = "io.openlune.secrets"

const keychainNamePrefix = "openlune-encoded:"

var (
	ErrNotFound    = errors.New("secret is missing; run openlune secret set <name>")
	ErrTooLarge    = errors.New("secret exceeds the OS credential store size limit")
	ErrUnavailable = errors.New("OS credential store is unavailable or access was denied; unlock it and check access for OpenLune")
)

type Store interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// ValidName excludes terminal controls and line breaks from names passed to the
// macOS security interactive interface. Values have no such naming restriction.
func ValidName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl)
}

// SafeError never returns arbitrary provider messages, which may include data.
func SafeError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound), errors.Is(err, keyring.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, ErrTooLarge), errors.Is(err, keyring.ErrSetDataTooBig):
		return ErrTooLarge
	default:
		return ErrUnavailable
	}
}

// Exists reports whether name is stored, never its value. A store with its own
// Exists answers without reading the value; any other value is read and
// discarded here. Failures other than absence are reduced to safe categories.
func Exists(store Store, name string) (bool, error) {
	var err error

	if presence, ok := store.(interface{ Exists(string) (bool, error) }); ok {
		var exists bool

		exists, err = presence.Exists(name)
		if err == nil {
			return exists, nil
		}
	} else if _, err = store.Get(name); err == nil {
		return true, nil
	}

	if err = SafeError(err); errors.Is(err, ErrNotFound) {
		return false, nil
	}

	return false, err
}

// OS implements Exists where the platform can answer without an unlock prompt:
// macOS and Linux. Windows Credential Manager never prompts, so its value is
// read and discarded.
type OS struct{}

func (OS) Get(name string) (string, error) {
	value, err := keyring.Get(Service, storageName(name))
	if err != nil {
		return "", SafeError(err)
	}

	return value, nil
}

func (OS) Set(name, value string) error {
	name = storageName(name)

	// go-keyring's macOS backend starts security before checking its interactive
	// command limit. Check the same limit first so oversized input leaves no child.
	if runtime.GOOS == "darwin" && keychainCommandSize(name, value) > 4096 {
		return ErrTooLarge
	}

	return SafeError(keyring.Set(Service, name, value))
}

func (OS) Delete(name string) error {
	return SafeError(keyring.Delete(Service, storageName(name)))
}

// security -i does not use POSIX shell quoting. Encode names whose quotes or
// backslashes the dependency's POSIX quoting would reinterpret. Reserve the
// encoding prefix to avoid collisions with literal names. Other accounts retain
// their existing storage identity.
func storageName(name string) string {
	if runtime.GOOS == "darwin" && (strings.ContainsAny(name, "\\\"'") || strings.HasPrefix(name, keychainNamePrefix)) {
		return keychainNamePrefix + base64.RawURLEncoding.EncodeToString([]byte(name))
	}

	return name
}

// keychainCommandSize mirrors go-keyring's quoting and base64 payload overhead
// so the preflight limit includes the complete security -i command.
func keychainCommandSize(name, value string) int {
	quotedNameSize := len(name)
	if strings.ContainsFunc(name, func(character rune) bool {
		return !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || strings.ContainsRune("_@%+=:,./-", character))
	}) {
		quotedNameSize += 2 + 4*strings.Count(name, "'")
	}

	return len("add-generic-password -U -s "+Service+" -a "+" -w go-keyring-base64:"+"\n") + quotedNameSize + base64.StdEncoding.EncodedLen(len(value))
}
