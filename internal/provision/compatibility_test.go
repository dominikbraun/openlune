package provision

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These fixtures were exported by the implementation before mise.Client was
// extracted. Keep both the encoded bytes and existing installation identities.
func TestSavedRecordsRemainCompatible(t *testing.T) {
	service, client := newTestService(t)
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

	recordPath, err := service.Install(context.Background(), previousLock)
	if err != nil {
		t.Fatal(err)
	}

	expectedRecord, err := os.ReadFile("testdata/records/launch-v3.json")
	if err != nil {
		t.Fatal(err)
	}

	expectedRecord = bytes.ReplaceAll(expectedRecord, []byte("@ENV@"), []byte(filepath.Dir(recordPath)))
	currentRecord, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(currentRecord, expectedRecord) {
		t.Fatal("local launch record encoding changed")
	}

	// Read the old record and reuse it without invoking the integration.
	if err := os.WriteFile(recordPath, expectedRecord, 0600); err != nil {
		t.Fatal(err)
	}

	calls := client.calls
	launch, err := LoadLaunch(context.Background(), recordPath)
	if err != nil || !strings.HasSuffix(launch.Command, "/bin/codegraph") {
		t.Fatalf("previous launch record was rejected: %+v, %v", launch, err)
	}

	if _, err := service.Install(context.Background(), previousLock); err != nil || client.calls != calls {
		t.Fatalf("previous installation was not reused: %v", err)
	}
}
