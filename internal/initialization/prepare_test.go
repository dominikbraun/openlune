package initialization_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dominikbraun/openlune/internal/initialization"
)

func TestExternalInitializerLookupAndEnvironment(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses POSIX executable lookup and PATH separators")

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	command := filepath.Join(root, "initializer")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nexit 91\n"), 0700); err != nil {
		t.Fatal(err)
	}

	declaration := initialization.Declaration{
		Command:     "initializer",
		Arguments:   []string{"", "${literal}"},
		Environment: map[string]string{"MODE": "initialize"},
	}
	server := map[string]string{
		"MODE":   "server",
		"SERVER": "literal",
	}
	inherited := map[string]string{
		"PATH": root,
		"MODE": "inherited",
		"HOME": "/fake/home",
	}
	inputs, err := initialization.ExternalInputs(root, "index", declaration, server, inherited)
	if err != nil || inputs.Executable != command || inputs.Environment["MODE"] != "initialize" || inputs.Environment["HOME"] != "/fake/home" || inputs.Environment["SERVER"] != "literal" {
		t.Fatalf("external initializer inputs = %#v, %v", inputs, err)
	}

	inputs.Declaration.Arguments[0] = "changed"
	inputs.Declaration.Environment["MODE"] = "changed"
	inputs.Environment["HOME"] = "changed"
	inputs.ServerEnvironment["SERVER"] = "changed"
	if declaration.Arguments[0] != "" || declaration.Environment["MODE"] != "initialize" || inherited["HOME"] != "/fake/home" || server["MODE"] != "server" || server["SERVER"] != "literal" {
		t.Fatal("prepared inputs alias caller data")
	}

	for _, path := range []string{"", filepath.Join(root, "missing")} {
		inherited["PATH"] = path
		if _, err := initialization.ExternalInputs(root, "index", declaration, server, inherited); err == nil {
			t.Fatalf("found initializer in missing PATH %q", path)
		}
	}

	for _, path := range []string{".", ":" + root, "missing:" + root} {
		inherited["PATH"] = path
		if inputs, err := initialization.ExternalInputs(root, "index", declaration, server, inherited); err != nil || inputs.Executable != command {
			t.Fatalf("valid relative PATH %q: %#v, %v", path, inputs, err)
		}
	}

	declaration.Command = command
	if _, err := initialization.ExternalInputs(root, "index", declaration, server, inherited); err != nil {
		t.Fatalf("absolute initializer depended on PATH lookup: %v", err)
	}

	if !reflect.DeepEqual(declaration.Arguments, []string{"", "${literal}"}) {
		t.Fatal("arguments changed during lookup")
	}
}
