package initialization_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/initialization"
)

func TestWindowsInitializerEnvironmentAndReuse(t *testing.T) {
	fixture := executionInputs(t, "success")
	inherited := initialization.EnvironmentMap(os.Environ())
	inherited["=C:"] = `C:\inherited-directory`
	server := map[string]string{
		"Path":    filepath.Dir(fixture.Executable),
		"Setting": "server",
	}
	declaration := fixture.Declaration
	declaration.Command = filepath.Base(fixture.Executable)
	declaration.Environment = map[string]string{"setting": "initializer"}

	inputs, err := initialization.ExternalInputs(fixture.RepositoryRoot, fixture.ServerID, declaration, server, inherited)
	if err != nil {
		t.Fatal(err)
	}

	if inputs.Environment["SETTING"] != "initializer" || inputs.Environment["=C:"] != inherited["=C:"] {
		t.Fatal("Windows override precedence or inherited drive directory was lost")
	}

	before, err := inputs.Digest()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := initialization.Execute(context.Background(), inputs, "", nil, nil); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(fixture.RepositoryRoot, "effects.json"))
	if err != nil {
		t.Fatal(err)
	}

	var evidence executionEvidence
	if err := json.Unmarshal(content, &evidence); err != nil {
		t.Fatal(err)
	}

	observed := initialization.EnvironmentMap(evidence.Environment)
	if observed["SETTING"] != "initializer" || observed["=C:"] != inherited["=C:"] {
		t.Fatal("effective child environment changed")
	}

	server["Setting"] = "shadowed change"
	inputs, err = initialization.ExternalInputs(fixture.RepositoryRoot, fixture.ServerID, declaration, server, inherited)
	if err != nil {
		t.Fatal(err)
	}

	after, err := inputs.Digest()
	if err != nil || before != after {
		t.Fatalf("shadowed Windows alias changed reuse identity: %v", err)
	}

	if action, err := initialization.Execute(context.Background(), inputs, "", nil, nil); err != nil || action != initialization.Reuse {
		t.Fatalf("reuse after shadowed environment change: %s, %v", action, err)
	}
}

func TestWindowsInitializerRejectsAmbiguousOverrides(t *testing.T) {
	declaration := initialization.Declaration{
		Command: "tool.exe",
		Environment: map[string]string{
			"Setting": "one",
			"SETTING": "two",
		},
	}
	if err := initialization.ValidateDeclaration(declaration, false); err == nil {
		t.Fatal("ambiguous case aliases silently selected a value")
	}
}
