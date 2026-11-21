package provision

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestManagedCommandPreparationAndOfflineReuse(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	recordPath, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := LoadCommand(t.Context(), recordPath, "initializer", nil); !errors.Is(err, ErrCommandLookupMissing) {
		t.Fatalf("missing command lookup = %v", err)
	}

	command := filepath.Join(filepath.Dir(recordPath), fixturePackage, "bin/initializer")
	writeTestFile(t, command, "#!/bin/sh\nexit 0\n", 0700)
	fixture.CommandPath = command
	beforeCalls := fixture.calls
	if err := service.PrepareCommand(t.Context(), recordPath, "initializer"); err != nil {
		t.Fatal(err)
	}

	if fixture.calls != beforeCalls+1 {
		t.Fatal("command preparation did not use the mise integration")
	}

	launch, err := LoadCommand(t.Context(), recordPath, "initializer", map[string]string{"CODEGRAPH_NO_DOWNLOAD": "initializer-value"})
	if err != nil || launch.Command != command || len(launch.Arguments) != 0 || !strings.Contains(strings.Join(launch.Environment, "\n"), "CODEGRAPH_NO_DOWNLOAD=initializer-value") {
		t.Fatalf("selected command/environment = %#v, %v", launch, err)
	}

	before := treeMetadata(t, service.storageDirectory)
	beforeCalls = fixture.calls
	fixture.DiscoveryError = "mise must remain unavailable"
	if err := service.PrepareCommand(t.Context(), recordPath, "initializer"); err != nil {
		t.Fatal(err)
	}

	if fixture.calls != beforeCalls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("cached command preparation ran mise or wrote files")
	}

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadCommand(t.Context(), recordPath, "initializer", nil); err == nil || errors.Is(err, ErrCommandLookupMissing) {
		t.Fatalf("missing saved executable treated as unprepared lookup: %v", err)
	}

	if err := service.PrepareCommand(t.Context(), recordPath, "initializer"); err == nil || fixture.calls != beforeCalls {
		t.Fatalf("missing saved executable triggered repair: %v", err)
	}
}

func TestManagedCommandRejectsOutsideExecutableAndQueryFailure(t *testing.T) {
	t.Parallel()

	for _, failQuery := range []bool{false, true} {
		t.Run(map[bool]string{false: "outside installation", true: "mise query failure"}[failQuery], func(t *testing.T) {
			service, fixture := newTestService(t)
			installation := testInstallation(t, service)
			recordPath, err := service.Install(t.Context(), installation, nil)
			if err != nil {
				t.Fatal(err)
			}

			fixture.CommandPath = filepath.Join(t.TempDir(), "outside")
			writeTestFile(t, fixture.CommandPath, "#!/bin/sh\nexit 0\n", 0700)
			if failQuery {
				fixture.DiscoveryError = "fixture query failed"
			}

			if err := service.PrepareCommand(t.Context(), recordPath, "initializer"); err == nil {
				t.Fatal("unsafe or failed command lookup succeeded")
			}

			if _, err := LoadCommand(t.Context(), recordPath, "initializer", nil); !errors.Is(err, ErrCommandLookupMissing) {
				t.Fatalf("failed discovery published a command record: %v", err)
			}
		})
	}
}
