package provision

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestInstallationIdentityUsesDeclarationsAndIntegration(t *testing.T) {
	recipe := qualifiedRecipe()
	recipe.Tools[0].VersionRequest = "latest"
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	identity, err := installation.Identity()
	if err != nil {
		t.Fatal(err)
	}

	// The installation owns a copy of all declaration data.
	recipe.Tools[0].VersionRequest = "other"
	recipe.Launch.Arguments[0] = "changed"
	recipe.Launch.Environment["CODEGRAPH_NO_DOWNLOAD"] = "changed"
	repeated, err := NewInstallation(installation.Recipe)
	if err != nil {
		t.Fatal(err)
	}

	repeatedIdentity, err := repeated.Identity()
	if err != nil || repeatedIdentity != identity {
		t.Fatalf("unchanged declaration changed identity: %v", err)
	}

	for _, change := range []func(*Installation){
		func(value *Installation) { value.Recipe.Tools[0].VersionRequest = "another-channel" },
		func(value *Installation) { slices.Reverse(value.Recipe.Tools) },
		func(value *Installation) { value.Recipe.Launch.Arguments = []string{"different", ""} },
		func(value *Installation) { value.Recipe.Launch.Environment["LITERAL"] = "" },
	} {
		changed, err := NewInstallation(installation.Recipe)
		if err != nil {
			t.Fatal(err)
		}

		change(&changed)

		changedIdentity, err := changed.Identity()
		if err != nil || changedIdentity == identity {
			t.Fatalf("changed declaration reused identity: %v", err)
		}
	}

	for _, change := range []func(*Installation){
		func(value *Installation) { value.FormatVersion++ },
		func(value *Installation) { value.RecipeRevision = "future" },
		func(value *Installation) { value.Platform = "linux/amd64" },
		func(value *Installation) { value.MiseVersion = "other" },
	} {
		changed := installation

		change(&changed)

		if err := changed.Validate(); err == nil {
			t.Fatal("incompatible integration metadata accepted")
		}
	}
}

func TestMovingSelectorReusesObservedLocalInstallation(t *testing.T) {
	service, fixture := newTestService(t)
	recipe := qualifiedRecipe()
	recipe.Tools[0].VersionRequest = "latest"
	fixture.Recipe = recipe
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(context.Background(), installation)
	if err != nil {
		t.Fatal(err)
	}

	// Reported concrete versions are local observations and never enter identity.
	editRecord(t, filepath.Dir(recordPath), func(record *launchRecord) {
		for index := range record.Installations {
			record.Installations[index].ResolvedVersion = "previously-installed-version"
		}
	})
	before := treeMetadata(t, service.storageDirectory)
	calls := fixture.calls
	repeated, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	reused, err := service.Install(context.Background(), repeated)
	if err != nil || reused != recordPath || fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatalf("moving selector upgraded or wrote local environment: %v", err)
	}

	content, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	var saved map[string]any

	if err := json.Unmarshal(content, &saved); err != nil {
		t.Fatal(err)
	}

	if _, found := saved["lock"]; found {
		t.Fatal("local record retained portable dependency lock")
	}
}
