package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestExternalLaunchUsesSavedExecutableAndLiteralEnvironment(t *testing.T) {
	requirePOSIXFixture(t, "server fixture requires a POSIX shell")

	root := t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	command := filepath.Join(root, "external")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nprintf '%s\\n' \"$INHERITED\" \"$LITERAL\" \"$PWD\" \"$@\"\n/bin/cat\n"), 0700); err != nil {
		t.Fatal(err)
	}

	saved := launches{
		Version:        1,
		RepositoryRoot: root,
		Servers: map[string]binding{"external": {External: &externalLaunch{
			Command:     command,
			Arguments:   []string{"${argument}"},
			Environment: map[string]string{"LITERAL": "${not-expanded}; $(not-run)"},
		}}},
	}
	content, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, LaunchPath), content, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "")
	t.Setenv("INHERITED", "client setting")
	t.Setenv("LITERAL", "wrong")
	var output, errorOutput bytes.Buffer
	if err := (Runner{Secrets: unavailableSecrets{}}).Run(context.Background(), root, "external", strings.NewReader("protocol\n"), &output, &errorOutput); err != nil {
		t.Fatal(err)
	}

	if output.String() != "client setting\n${not-expanded}; $(not-run)\n"+root+"\n${argument}\nprotocol\n" || errorOutput.Len() != 0 {
		t.Fatalf("external launch changed protocol or settings: %q / %s", &output, &errorOutput)
	}

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}

	output.Reset()
	if err := (Runner{Secrets: unavailableSecrets{}}).Run(context.Background(), root, "external", nil, &output, &errorOutput); err == nil || output.Len() != 0 {
		t.Fatalf("missing saved prerequisite launched: %v", err)
	}
}

func TestInvalidSavedLaunches(t *testing.T) {
	for _, content := range []string{
		`{"version":99,"repositoryRoot":"/repo","servers":{}}`,
		`{"version":1,"repositoryRoot":"/other","servers":{}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"recordPath":"/other/launch.json","managed":{"command":"server"}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"PATH-fallback"}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{},"unknown":true}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":{"env":"SOURCE"}}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":["other:SOURCE"]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":[]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":null}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":["env:SOURCE",null]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":[["env:SOURCE"]]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":42}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":true}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":["env:SOURCE",42]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":["env:SOURCE",true]}}}}`,
		`{"version":1,"repositoryRoot":"/repo","servers":{"server":{"external":{"command":"/bin/cat"},"envFrom":{"TOKEN":["env:SOURCE",{}]}}}}`,
	} {
		if _, err := decodeLaunches([]byte(content), "/repo", func() (string, error) { return Storage("/repo"), nil }); err == nil {
			t.Fatalf("accepted invalid launch state: %s", content)
		}
	}
}

func TestEnvironmentReferenceNamesAreLiteral(t *testing.T) {
	for _, source := range []string{"OPENLUNE_SOURCE:PART", "env:OPENLUNE_SOURCE", " OPENLUNE_SOURCE "} {
		t.Run(source, func(t *testing.T) {
			t.Setenv(source, "literal credential")
			references := map[string]spec.EnvironmentSources{"TOKEN": {"env:" + source}}
			if err := validateEnvironmentFrom(nil, references, false); err != nil {
				t.Fatal(err)
			}

			resolved, err := resolveEnvironmentFrom("server", references, nil)
			if err != nil {
				t.Fatal(err)
			}

			if resolved["TOKEN"] != "literal credential" {
				t.Fatalf("reference source name changed: %q", references["TOKEN"])
			}
		})
	}
}

type unavailableSecrets struct{}

func (unavailableSecrets) Get(string) (string, error) { return "", credentialstore.ErrNotFound }
func (unavailableSecrets) Set(string, string) error   { panic("unexpected write") }
func (unavailableSecrets) Delete(string) error        { panic("unexpected delete") }

func requirePOSIXFixture(t *testing.T, reason string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
