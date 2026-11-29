//go:build windows

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// This is a native process check, independent of installed AI clients and mise.
// Build tags keep Windows process and path assertions out of other host runs.
func TestWindowsCLIExternalWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	directory := filepath.Join(t.TempDir(), "Windows workflow with spaces")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}

	binary := filepath.Join(directory, "openlune.exe")
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/openlune")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v: %s", err, output)
	}

	helper := filepath.Join(directory, "probe.exe")
	source := filepath.Join(directory, "probe.go")
	if err := os.WriteFile(source, []byte(windowsWorkflowProbe), 0600); err != nil {
		t.Fatal(err)
	}

	build = exec.CommandContext(ctx, "go", "build", "-o", helper, source)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build probe: %v: %s", err, output)
	}

	wrapper := filepath.Join(directory, "probe wrapper.cmd")
	if err := os.WriteFile(wrapper, []byte("@\"%~dp0probe.exe\" %*\r\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Only managed installations need %LocalAppData%.
	version := exec.CommandContext(ctx, binary, "version")
	version.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	if output, err := version.CombinedOutput(); err != nil {
		t.Fatalf("version without LocalAppData: %v: %s", err, output)
	}

	for _, clientID := range []string{"copilot", "claude-code"} {
		for _, executable := range []string{helper, wrapper} {
			t.Run(clientID+"/"+filepath.Ext(executable), func(t *testing.T) {
				root := filepath.Join(t.TempDir(), "repository with spaces")
				home := filepath.Join(t.TempDir(), "fake home")

				for _, name := range []string{filepath.Join(root, "openlune"), home} {
					if err := os.MkdirAll(name, 0700); err != nil {
						t.Fatal(err)
					}
				}

				environment := windowsWorkflowEnvironment(home)
				run := func(input string, arguments ...string) ([]byte, error) {
					t.Helper()

					command := exec.CommandContext(ctx, binary, arguments...)
					command.Dir = root
					command.Env = environment
					command.Stdin = strings.NewReader(input)

					return command.CombinedOutput()
				}

				success := func(arguments ...string) []byte {
					t.Helper()

					output, err := run("", arguments...)
					if err != nil {
						t.Fatalf("%v: %v: %s", arguments, err, output)
					}

					return output
				}

				literalArguments := []string{"space value", "café日本語", "&|<>^!", "%PATH%", "", `C:\trailing\`}
				// cmd wrappers conventionally forward to modern CRT programs such
				// as Node. The Go probe has legacy doubled-quote parsing, so test
				// embedded quotes only on the direct executable path here.
				if filepath.Ext(executable) == ".exe" {
					literalArguments = append(literalArguments, `"quoted"`)
				}

				literalEnvironment := `spaces café &|<>^! %PATH% "quoted"`
				encoded := func(value any) string {
					content, err := json.Marshal(value)
					if err != nil {
						t.Fatal(err)
					}

					return string(content)
				}

				initEvidence := filepath.Join(root, "init evidence.jsonl")
				launchEvidence := filepath.Join(root, "launch evidence.jsonl")
				manifest := fmt.Sprintf(`version: "0.1"
instructions:
  project:
    source: instructions.md
mcp:
  probe:
    transport: stdio
    command: %s
    args: %s
    env: {OPENLUNE_PROBE_VALUE: %s}
    initialize:
      command: %s
      args: %s
      env: {OPENLUNE_PROBE_VALUE: %s}
`, encoded(executable), encoded(append([]string{"launch", launchEvidence}, literalArguments...)), encoded(literalEnvironment), encoded(executable), encoded(append([]string{"init", initEvidence}, literalArguments...)), encoded(literalEnvironment))
				if err := os.WriteFile(filepath.Join(root, "openlune/instructions.md"), []byte("Windows workflow instructions\n"), 0600); err != nil {
					t.Fatal(err)
				}

				manifestPath := filepath.Join(root, "openlune/manifest.yaml")
				if err := os.WriteFile(manifestPath, []byte(manifest), 0600); err != nil {
					t.Fatal(err)
				}

				// Choosing a client saves it under .openlune; later plans must write nothing.
				success("plan", "--client", clientID, "--plain")
				before := integrationMetadata(t, root)
				success("plan", "--plain")

				if !bytes.Equal(before, integrationMetadata(t, root)) {
					t.Fatal("plan wrote repository files")
				}

				if output, err := run("", "verify", "--client", clientID); err == nil {
					t.Fatalf("fresh verify succeeded: %s", output)
				}

				if !bytes.Equal(before, integrationMetadata(t, root)) {
					t.Fatal("fresh verify wrote repository files")
				}

				success("apply", "--client", clientID, "--yes")
				assertWindowsProbe(t, initEvidence, literalArguments, literalEnvironment)
				success("verify")
				before = integrationMetadata(t, root)
				repeated := success("apply", "--yes")

				if !bytes.Contains(repeated, []byte("Up to date.")) || !bytes.Equal(before, integrationMetadata(t, root)) {
					t.Fatalf("repeat apply wrote files or reran initialization: %s", repeated)
				}

				// Client entries pass the canonical root apply saved.
				canonicalRoot, err := filepath.EvalSymlinks(root)
				if err != nil {
					t.Fatal(err)
				}

				protocol := "{\"jsonrpc\":\"2.0\",\"id\":1}\n日本語\t\r\n"
				output, err := run(protocol, "mcp", "run", "--root", canonicalRoot, "--server", "probe")
				if err != nil || string(output) != protocol {
					t.Fatalf("saved launch changed protocol bytes: %v: %q", err, output)
				}

				assertWindowsProbe(t, launchEvidence, literalArguments, literalEnvironment)

				// Removing the saved prerequisite must fail without starting another process.
				savedExecutable := executable + ".temporarily-hidden"
				if err := os.Rename(executable, savedExecutable); err != nil {
					t.Fatal(err)
				}

				output, launchErr := run(protocol, "mcp", "run", "--root", canonicalRoot, "--server", "probe")
				restoreErr := os.Rename(savedExecutable, executable)

				if restoreErr != nil {
					t.Fatal(restoreErr)
				}

				if launchErr == nil || !bytes.Contains(output, []byte("probe")) {
					t.Fatalf("missing prerequisite accepted or lacked resource context: %v: %s", launchErr, output)
				}

				assertWindowsProbe(t, launchEvidence, literalArguments, literalEnvironment)

				nativeInstructions := filepath.Join(root, ".github", "copilot-instructions.md")

				if clientID == "claude-code" {
					nativeInstructions = filepath.Join(root, "CLAUDE.md")
				}

				preserved := []byte("contributor edits must remain\n")
				if err := os.WriteFile(nativeInstructions, preserved, 0600); err != nil {
					t.Fatal(err)
				}

				if output, err := run("", "apply", "--yes"); err == nil {
					t.Fatalf("apply overwrote contributor edits: %s", output)
				}

				actual, err := os.ReadFile(nativeInstructions)
				if err != nil || !bytes.Equal(actual, preserved) {
					t.Fatalf("contributor edits lost: %v: %q", err, actual)
				}
			})
		}
	}
}

func windowsWorkflowEnvironment(home string) []string {
	replacements := map[string]string{
		"HOME":                 home,
		"USERPROFILE":          home,
		"APPDATA":              filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":         filepath.Join(home, "AppData", "Local"),
		"OPENLUNE_PROBE_VALUE": "inherited value must be overridden",
	}

	environment := make([]string, 0, len(os.Environ())+len(replacements))

	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")

		if _, replace := replacements[strings.ToUpper(key)]; !replace {
			environment = append(environment, entry)
		}
	}

	for key, value := range replacements {
		environment = append(environment, key+"="+value)
	}

	return environment
}

func assertWindowsProbe(t *testing.T, name string, arguments []string, environment string) {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	var evidence struct {
		Args []string
		Env  string
	}

	if err := json.Unmarshal(bytes.TrimSpace(content), &evidence); err != nil {
		t.Fatalf("expected one probe invocation: %v: %s", err, content)
	}

	if !reflect.DeepEqual(evidence.Args, arguments) || evidence.Env != environment {
		t.Fatalf("literal values changed: %#v", evidence)
	}
}

const windowsWorkflowProbe = `package main

import (
	"encoding/json"
	"io"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		os.Exit(2)
	}

	file, err := os.OpenFile(os.Args[2], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		panic(err)
	}

	err = json.NewEncoder(file).Encode(struct {
		Args []string
		Env  string
	}{
		Args: os.Args[3:],
		Env:  os.Getenv("OPENLUNE_PROBE_VALUE"),
	})
	if err != nil {
		panic(err)
	}

	if err = file.Close(); err != nil {
		panic(err)
	}

	if os.Args[1] == "launch" {
		if _, err = io.Copy(os.Stdout, os.Stdin); err != nil {
			panic(err)
		}
	}
}

`
