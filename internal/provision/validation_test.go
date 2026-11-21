package provision

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
)

func TestManagedToolSets(t *testing.T) {
	t.Parallel()

	for _, recipe := range []Recipe{
		{
			Tools: []mise.ToolRequirement{
				{Tool: "github:example/native-server", VersionRequest: "v7"},
			},
			Launch: LaunchSpec{Command: "native-server"},
		},
		{
			Tools: []mise.ToolRequirement{
				{Tool: "python", VersionRequest: "3.13"},
				{Tool: "uv", VersionRequest: "latest"},
				{Tool: "pypi:example-server", VersionRequest: "~=2.0"},
			},
			Launch: LaunchSpec{
				Command:     "python-server",
				Arguments:   []string{"--stdio", "argument with spaces"},
				Environment: map[string]string{"EXAMPLE_SETTING": "literal ${HOME}"},
			},
		},
		{
			Tools: []mise.ToolRequirement{
				{Tool: "node", VersionRequest: "lts"},
				{Tool: "python", VersionRequest: "3.13.9"},
				{Tool: "java", VersionRequest: "temurin-25"},
				{Tool: "future-backend:any-tool", VersionRequest: "opaque-revision"},
			},
			Launch: LaunchSpec{Command: "mixed-server"},
		},
	} {
		t.Run(recipe.Launch.Command, func(t *testing.T) {
			t.Parallel()

			service, client := newTestService(t)
			client.Recipe = recipe
			ctx := context.Background()
			installation, err := NewInstallation(recipe)
			if err != nil {
				t.Fatal(err)
			}

			recordPath, err := service.Install(ctx, installation, nil)
			if err != nil {
				t.Fatal(err)
			}

			launch, err := loadSavedLaunch(ctx, recordPath)
			if err != nil {
				t.Fatal(err)
			}

			if launch.Command != filepath.Join(filepath.Dir(recordPath), fixtureExecutablePath(recipe)) || !slices.Equal(launch.Arguments, recipe.Launch.Arguments) {
				t.Fatalf("launch ignored user recipe: %+v", launch)
			}

			for key, value := range recipe.Launch.Environment {
				if !slices.Contains(launch.Environment, key+"="+value) {
					t.Fatalf("literal launch setting %s not preserved", key)
				}
			}

			operations := client.calls
			if _, err := service.Install(ctx, installation, nil); err != nil || client.calls != operations {
				t.Fatalf("tool recipe could not reuse installation: %v", err)
			}
		})
	}
}

func TestDiscoveryFailuresPublishNoRecord(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		change func(*fakeMiseProcess)
	}{
		{
			name: "missing listed tool",
			change: func(client *fakeMiseProcess) {
				client.MissingRequirement = true
			},
		},
		{
			name: "empty listing",
			change: func(client *fakeMiseProcess) {
				client.EmptyInstallations = true
			},
		},
		{
			name: "external installation",
			change: func(client *fakeMiseProcess) {
				client.OutsidePath = true
			},
		},
		{
			name: "command discovery fails",
			change: func(client *fakeMiseProcess) {
				client.DiscoveryError = "command unavailable"
			},
		},
		{
			name: "PATH fallback executable",
			change: func(client *fakeMiseProcess) {
				client.CommandPath = "/bin/sh"
			},
		},
		{
			name: "relative executable",
			change: func(client *fakeMiseProcess) {
				client.CommandPath = "relative/server"
			},
		},
		{
			name: "missing PATH",
			change: func(client *fakeMiseProcess) {
				client.Environment = map[string]string{}
			},
		},
		{
			name: "unmanaged PATH",
			change: func(client *fakeMiseProcess) {
				client.Environment = map[string]string{"PATH": "/usr/local/bin:/usr/bin"}
			},
		},

		{
			name: "managed HOME overridden",
			change: func(client *fakeMiseProcess) {
				client.Environment = map[string]string{"PATH": "/usr/bin:/bin", "HOME": "/personal"}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			service, client := newTestService(t)
			installation := testInstallation(t, service)
			test.change(client)

			if _, err := service.Install(context.Background(), installation, nil); err == nil {
				t.Fatal("unsafe/failed discovery published an installation")
			}

			identity, err := installation.Identity()
			if err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(service.storageDirectory, "installations", identity, "launch.json")); !os.IsNotExist(err) {
				t.Fatalf("discovery failure published record: %v", err)
			}
		})
	}
}

func TestDiscoveredPATHPreservesMiseSelection(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses POSIX system paths and PATH separators")

	firstInstallation := t.TempDir()
	secondInstallation := t.TempDir()
	roots := []string{firstInstallation, secondInstallation}

	for _, value := range []string{
		firstInstallation + ":" + secondInstallation,
		secondInstallation + ":" + firstInstallation,
		"/usr/bin:/bin",
	} {
		if err := validateLaunchPath(value, roots); err != nil {
			t.Fatalf("OpenLune overrode mise's PATH policy: %v", err)
		}
	}

	for _, value := range []string{"", ":" + firstInstallation, "relative:" + secondInstallation} {
		if err := validateLaunchPath(value, roots); err == nil {
			t.Fatalf("unsafe PATH accepted: %q", value)
		}
	}
}

func TestRecipeValidationAndCopy(t *testing.T) {
	for _, mutate := range []func(*Recipe){
		func(recipe *Recipe) { recipe.Tools = nil },
		func(recipe *Recipe) { recipe.Tools[0].Tool = "" },
		func(recipe *Recipe) { recipe.Tools[0].VersionRequest = "" },
		func(recipe *Recipe) { recipe.Tools = append(recipe.Tools, recipe.Tools[0]) },
		func(recipe *Recipe) { recipe.Launch.Command = "../command" },
		func(recipe *Recipe) { recipe.Launch.Environment = map[string]string{"PATH": "/unmanaged"} },
		func(recipe *Recipe) { recipe.Launch.Environment = map[string]string{"MISE_DATA_DIR": "/unmanaged"} },
		func(recipe *Recipe) { recipe.Launch.Arguments = []string{"invalid\x00argument"} },
	} {
		recipe := qualifiedRecipe()
		mutate(&recipe)

		if err := recipe.Validate(); err == nil {
			t.Fatalf("invalid recipe accepted: %+v", recipe)
		}
	}

	recipe := qualifiedRecipe()
	copiedRecipe := recipe.clone()
	copiedRecipe.Tools[0].Tool = "changed"
	copiedRecipe.Launch.Arguments[0] = "changed"
	copiedRecipe.Launch.Environment["CODEGRAPH_NO_DOWNLOAD"] = "changed"

	if recipe.Tools[0].Tool != "node" || recipe.Launch.Arguments[0] != "serve" || recipe.Launch.Environment["CODEGRAPH_NO_DOWNLOAD"] != "1" {
		t.Fatal("recipe copy shares mutable launch state")
	}
}

func TestLaunchWithoutArguments(t *testing.T) {
	t.Parallel()

	for _, arguments := range [][]string{nil, {}} {
		service, client := newTestService(t)
		recipe := qualifiedRecipe()
		recipe.Launch.Arguments = arguments
		client.Recipe = recipe
		installation, err := NewInstallation(recipe)
		if err != nil {
			t.Fatal(err)
		}

		recordPath, err := service.Install(context.Background(), installation, nil)
		if err != nil {
			t.Fatal(err)
		}

		launch, err := loadSavedLaunch(context.Background(), recordPath)
		if err != nil || len(launch.Arguments) != 0 {
			t.Fatalf("no-argument launch: %+v, %v", launch, err)
		}
	}
}
