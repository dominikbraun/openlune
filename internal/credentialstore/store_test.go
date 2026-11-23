package credentialstore

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestSafeErrorDiscardsProviderData(t *testing.T) {
	for _, test := range []struct {
		err  error
		want error
	}{
		{
			err:  errors.New("credential-sentinel"),
			want: ErrUnavailable,
		},
		{
			err:  keyring.ErrNotFound,
			want: ErrNotFound,
		},
		{
			err:  keyring.ErrSetDataTooBig,
			want: ErrTooLarge,
		},
		{
			err:  nil,
			want: nil,
		},
	} {
		if got := SafeError(test.err); got != test.want {
			t.Fatalf("category = %v, want %v", got, test.want)
		}
	}
}

// Opt in only on a host where access to the user's native credential service is
// authorized. Only a unique disposable name and explicitly nonsecret data are used.
func TestOSCredentialStore(t *testing.T) {
	if os.Getenv("OPENLUNE_TEST_OS_CREDENTIAL_STORE") != "1" {
		t.Skip("set OPENLUNE_TEST_OS_CREDENTIAL_STORE=1 to exercise the native store")
	}

	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}

	name := "openlune-disposable-test-" + hex.EncodeToString(random[:])
	store := OS{}
	t.Cleanup(func() {
		if err := store.Delete(name); err != nil && !errors.Is(err, ErrNotFound) {
			t.Errorf("delete disposable credential %q: %v", name, err)
		}
	})

	if _, err := store.Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("read missing disposable credential %q: %v", name, err)
	}

	if exists, err := Exists(store, name); exists || err != nil {
		t.Fatalf("missing disposable credential %q exists=%t, error=%v", name, exists, err)
	}

	for _, value := range []string{"NONSECRET OpenLune test sentinel", "NONSECRET replacement 日本語\n\"' $()", ""} {
		if err := store.Set(name, value); err != nil {
			t.Fatalf("set disposable credential %q: %v", name, err)
		}

		got, err := store.Get(name)
		if err != nil || got != value {
			t.Fatalf("read disposable credential %q: mismatch=%t, error=%v", name, got != value, err)
		}

		if exists, err := Exists(store, name); !exists || err != nil {
			t.Fatalf("stored disposable credential %q exists=%t, error=%v", name, exists, err)
		}
	}

	if err := store.Delete(name); err != nil {
		t.Fatalf("delete disposable credential %q: %v", name, err)
	}

	if _, err := store.Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("read deleted disposable credential %q: %v", name, err)
	}
}

type readOnlyStore struct {
	values map[string]string
	err    error
}

func (store readOnlyStore) Get(name string) (string, error) {
	if store.err != nil {
		return "", store.err
	}

	value, exists := store.values[name]
	if !exists {
		return "", keyring.ErrNotFound
	}

	return value, nil
}

func (readOnlyStore) Set(string, string) error { panic("presence check wrote a credential") }
func (readOnlyStore) Delete(string) error      { panic("presence check deleted a credential") }

type attributeStore struct {
	readOnlyStore
	exists bool
	err    error
}

func (attributeStore) Get(string) (string, error) { panic("presence check read a value") }

func (store attributeStore) Exists(string) (bool, error) { return store.exists, store.err }

func TestExistsReportsPresenceWithoutProviderData(t *testing.T) {
	const sentinel = "credential-sentinel"

	for _, test := range []struct {
		name   string
		store  Store
		exists bool
		err    error
	}{
		{
			name:   "read and discarded",
			store:  readOnlyStore{values: map[string]string{"token": sentinel}},
			exists: true,
		},
		{
			name:   "empty value is stored",
			store:  readOnlyStore{values: map[string]string{"token": ""}},
			exists: true,
		},
		{
			name:  "missing",
			store: readOnlyStore{},
		},
		{
			name:  "unavailable",
			store: readOnlyStore{err: errors.New(sentinel)},
			err:   ErrUnavailable,
		},
		{
			name:   "answered without reading",
			store:  attributeStore{exists: true},
			exists: true,
		},
		{
			name:  "missing without reading",
			store: attributeStore{},
		},
		{
			name:  "unavailable without reading",
			store: attributeStore{err: errors.New(sentinel)},
			err:   ErrUnavailable,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if exists, err := Exists(test.store, "token"); exists != test.exists || err != test.err {
				t.Fatalf("exists=%t, error=%v", exists, err)
			}
		})
	}
}

func TestKeychainCommandLimitAccountsForEncodingAndQuotedNames(t *testing.T) {
	name := "a 'quoted' name"
	value := strings.Repeat("x", 4000)
	if keychainCommandSize(name, value) <= 4096 || keychainCommandSize("token", "") >= 4096 {
		t.Fatal("credential input limit does not account for base64")
	}

	if keychainCommandSize(name, "")-keychainCommandSize("token", "") != len(name)-len("token")+2+8 {
		t.Fatal("credential input limit does not account for name escaping")
	}
}

func TestStorageNamesPreserveDistinctLiteralNames(t *testing.T) {
	names := []string{"ab", `a\b`, "a'b", `a"b`, "name with spaces", "日本語", keychainNamePrefix + "YVxi"}
	seen := make(map[string]string)

	for _, name := range names {
		account := storageName(name)
		if prior, exists := seen[account]; exists {
			t.Fatalf("names %q and %q share an account", prior, name)
		}
		seen[account] = name

		if runtime.GOOS != "darwin" || !strings.ContainsAny(name, "\\\"'") && !strings.HasPrefix(name, keychainNamePrefix) {
			if account != name {
				t.Fatalf("changed existing account for %q", name)
			}
			continue
		}

		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(account, keychainNamePrefix))
		if err != nil || string(decoded) != name || strings.ContainsAny(account, "\\\"' ") {
			t.Fatalf("account does not preserve literal name %q", name)
		}
	}
}

func TestOSCredentialStoreLiteralNames(t *testing.T) {
	if os.Getenv("OPENLUNE_TEST_OS_CREDENTIAL_STORE") != "1" {
		t.Skip("set OPENLUNE_TEST_OS_CREDENTIAL_STORE=1 to exercise the native store")
	}

	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}

	prefix := "openlune-disposable-test-" + hex.EncodeToString(random[:])
	names := []string{prefix + "ab", prefix + `a\b`, prefix + "a'b", prefix + `a"b`, prefix + " 日本語"}
	// A literal name matching an encoded account must remain a separate secret.
	names = append(names, keychainNamePrefix+base64.RawURLEncoding.EncodeToString([]byte(names[1])))
	store := OS{}

	for index, name := range names {
		t.Cleanup(func() {
			if err := store.Delete(name); err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("delete disposable credential %q: %v", name, err)
			}
		})

		if err := store.Set(name, fmt.Sprintf("NONSECRET sentinel %d", index)); err != nil {
			t.Fatalf("set disposable credential %q: %v", name, err)
		}
	}

	for index, name := range names {
		got, err := store.Get(name)
		if err != nil || got != fmt.Sprintf("NONSECRET sentinel %d", index) {
			t.Fatalf("literal name %q was inaccessible or collided: %v", name, err)
		}

		if err := store.Set(name, "NONSECRET replacement"); err != nil {
			t.Fatal(err)
		}

		if got, err := store.Get(name); err != nil || got != "NONSECRET replacement" {
			t.Fatalf("replacement failed for %q: %v", name, err)
		}

		if err := store.Delete(name); err != nil {
			t.Fatal(err)
		}

		if _, err := store.Get(name); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleted credential %q remained accessible: %v", name, err)
		}
	}
}

func TestSecretNames(t *testing.T) {
	for _, name := range []string{"github-token", "team/token", "日本語", "name with spaces", "a'quote", `a\b`, `a"b`, "env:literal", "a=b"} {
		if !ValidName(name) {
			t.Fatalf("rejected name %q", name)
		}
	}

	for _, name := range []string{"", "bad\x00name", "bad\nname", "bad\x1bname", "bad\xffname"} {
		if ValidName(name) {
			t.Fatalf("accepted name %q", name)
		}
	}
}
