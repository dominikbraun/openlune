package provision

import (
	"bytes"
	"os"
	"testing"
)

// Keep portable lock bytes and installation identities unchanged when local
// launch metadata changes. This fixture predates the mise.Client extraction.
func TestPortableLockRemainsCompatible(t *testing.T) {
	service, _ := newTestService(t)
	lock := resolveTestLock(t, service)
	encoded, err := lock.Encode()
	if err != nil {
		t.Fatal(err)
	}

	expectedLock, err := os.ReadFile("testdata/records/lock-v2.json")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, expectedLock) {
		t.Fatal("portable lock encoding changed")
	}

	previousLock, err := DecodeLock(expectedLock)
	if err != nil {
		t.Fatal(err)
	}

	previousIdentity, err := previousLock.Identity()
	if err != nil {
		t.Fatal(err)
	}

	identity, err := lock.Identity()
	if err != nil || identity != previousIdentity {
		t.Fatalf("portable lock identity changed: %s, %v", identity, err)
	}
}
