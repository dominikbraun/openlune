package initialization_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/initialization"
)

type executionEvidence struct {
	Arguments   []string
	Environment []string
	Directory   string
	Input       string
	Attempt     initialization.Attempt
}

// TestInitializerProcess is invoked directly as an executable by Execute.
// The helper checks persisted state before recording any command effects.
func TestInitializerProcess(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		return
	}

	if len(os.Args) <= separator+1 {
		os.Exit(90)
	}

	mode := os.Args[separator+1]
	root, err := os.Getwd()
	if err != nil {
		os.Exit(91)
	}

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(92)
	}

	attemptPath, err := initialization.AttemptPath("repository-index")
	if err != nil {
		os.Exit(93)
	}

	content, err := os.ReadFile(attemptPath)
	if err != nil {
		os.Exit(94)
	}

	attempt, err := initialization.DecodeAttempt(content)
	if err != nil || attempt.Status != initialization.Started {
		os.Exit(95)
	}

	evidence, err := json.Marshal(executionEvidence{
		Arguments:   os.Args[separator+2:],
		Environment: os.Environ(),
		Directory:   root,
		Input:       string(input),
		Attempt:     attempt,
	})
	if err != nil || os.WriteFile("effects.json", evidence, 0600) != nil {
		os.Exit(96)
	}

	if mode == "edit-success" || mode == "edit-failure" {
		// Preserve a valid started attempt, but change the observed bytes so the
		// final publication cannot overwrite state changed during execution.
		if err := os.WriteFile(attemptPath, append(content, '\n'), 0600); err != nil {
			os.Exit(97)
		}
	}

	fmt.Fprint(os.Stdout, "initializer output\n")
	fmt.Fprint(os.Stderr, "initializer diagnostic\n")

	switch mode {
	case "failure", "edit-failure":
		os.Exit(17)
	case "wait":
		time.Sleep(time.Hour)
	}

	os.Exit(0)
}

func executionInputs(t *testing.T, mode string) initialization.Inputs {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	return initialization.Inputs{
		ServerID:       "repository-index",
		RepositoryRoot: root,
		Declaration: initialization.Declaration{
			Command:   executable,
			Arguments: []string{"-test.run=^TestInitializerProcess$", "--", mode, "", "${literal}", "a; b", "$(no-shell)", "line\nbreak"},
		},
		Executable: executable,
		Environment: map[string]string{
			"OPENLUNE_INITIALIZER_FIXTURE": "1",
			"LITERAL":                      "${unchanged} $(not-a-command)",
			"EMPTY":                        "",
			"HOME":                         filepath.Join(root, "fake-home"),
		},
	}
}

func savedAttempt(t *testing.T, inputs initialization.Inputs) initialization.Attempt {
	t.Helper()
	name, err := initialization.AttemptPath(inputs.ServerID)
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(inputs.RepositoryRoot, name))
	if err != nil {
		t.Fatal(err)
	}

	attempt, err := initialization.DecodeAttempt(content)
	if err != nil {
		t.Fatal(err)
	}

	return attempt
}

func TestExecuteLiteralInputsAndReuse(t *testing.T) {
	t.Setenv("OPENLUNE_MUST_NOT_INHERIT", "parent-only")
	inputs := executionInputs(t, "success")
	var output, errorOutput bytes.Buffer

	action, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, &output, &errorOutput)
	if err != nil || action != initialization.Run {
		t.Fatalf("Execute = %q, %v", action, err)
	}

	content, err := os.ReadFile(filepath.Join(inputs.RepositoryRoot, "effects.json"))
	if err != nil {
		t.Fatal(err)
	}

	var evidence executionEvidence

	if err := json.Unmarshal(content, &evidence); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(evidence.Arguments, inputs.Declaration.Arguments[3:]) || evidence.Directory != inputs.RepositoryRoot || evidence.Input != "" || evidence.Attempt.Status != initialization.Started {
		t.Fatalf("initializer received unexpected arguments, root, input or attempt: %#v", evidence)
	}

	expectedEnvironment := make([]string, 0, len(inputs.Environment))

	for name, value := range inputs.Environment {
		expectedEnvironment = append(expectedEnvironment, name+"="+value)
	}

	evidence.Environment = withoutWindowsSystemRoot(evidence.Environment)
	slices.Sort(expectedEnvironment)
	slices.Sort(evidence.Environment)
	if !slices.Equal(evidence.Environment, expectedEnvironment) {
		t.Fatalf("environment = %q, want %q", evidence.Environment, expectedEnvironment)
	}

	if output.String() != "initializer output\n" || errorOutput.String() != "initializer diagnostic\n" {
		t.Fatalf("unexpected command streams: %q / %q", output.String(), errorOutput.String())
	}

	attempt := savedAttempt(t, inputs)
	digest, err := inputs.Digest()
	if err != nil || attempt.InputDigest != digest || attempt.Status != initialization.Succeeded {
		t.Fatalf("saved attempt = %#v, digest error = %v", attempt, err)
	}

	attemptPath, err := initialization.AttemptPath(inputs.ServerID)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{".openlune", ".openlune/initialization", attemptPath} {
		info, err := os.Stat(filepath.Join(inputs.RepositoryRoot, name))
		if err != nil {
			t.Fatal(err)
		}

		want := os.FileMode(0700)
		if !info.IsDir() {
			want = 0600
		}

		if runtime.GOOS != "windows" && info.Mode().Perm() != want {
			t.Fatalf("%s permissions = %o, want %o", name, info.Mode().Perm(), want)
		}
	}

	oldTime := time.Unix(1000, 0)
	for _, name := range []string{attemptPath, "effects.json"} {
		if err := os.Chtimes(filepath.Join(inputs.RepositoryRoot, name), oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}

	action, err = initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil)
	if err != nil || action != initialization.Reuse {
		t.Fatalf("reuse = %q, %v", action, err)
	}

	for _, name := range []string{attemptPath, "effects.json"} {
		info, err := os.Stat(filepath.Join(inputs.RepositoryRoot, name))
		if err != nil || !info.ModTime().Equal(oldTime) {
			t.Fatalf("reuse changed %s: %v", name, err)
		}
	}

	inputs.Environment["LITERAL"] = "changed"
	inputs.Declaration.Environment = map[string]string{"LITERAL": "changed"}
	if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err == nil || !strings.Contains(err.Error(), "--rerun-init") {
		t.Fatalf("changed successful inputs did not require rerun: %v", err)
	}

	if _, err := initialization.Execute(t.Context(), inputs, initialization.Retry, nil, nil); err == nil {
		t.Fatal("retry repeated a successful initialization")
	}

	if _, err := initialization.Execute(t.Context(), inputs, initialization.Rerun, nil, nil); err != nil {
		t.Fatal(err)
	}

	if savedAttempt(t, inputs).InputDigest == attempt.InputDigest {
		t.Fatal("rerun did not publish the changed input identity")
	}
}

func TestExecuteFailureRequiresExplicitRetry(t *testing.T) {
	inputs := executionInputs(t, "failure")
	_, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil)
	var exitError *exec.ExitError

	if !errors.As(err, &exitError) || exitError.ExitCode() != 17 {
		t.Fatalf("expected initializer exit 17, got %v", err)
	}

	for _, detail := range []string{inputs.ServerID, "run initializer", "anything the initializer changed", "clean up", "--retry-init"} {
		if !strings.Contains(err.Error(), detail) {
			t.Fatalf("missing %q in failure: %v", detail, err)
		}
	}

	if savedAttempt(t, inputs).Status != initialization.Failed {
		t.Fatal("nonzero exit did not save failure")
	}

	inputs.Declaration.Arguments[2] = "success"
	for _, decision := range []initialization.Decision{initialization.NoDecision, initialization.Rerun} {
		if _, err := initialization.Execute(t.Context(), inputs, decision, nil, nil); err == nil {
			t.Fatalf("failure allowed implicit retry with %q", decision)
		}
	}

	if _, err := initialization.Execute(t.Context(), inputs, initialization.Retry, nil, nil); err != nil {
		t.Fatal(err)
	}

	if savedAttempt(t, inputs).Status != initialization.Succeeded {
		t.Fatal("explicit retry did not save success")
	}
}

type cancelOnOutput struct {
	cancel context.CancelFunc
}

func (writer cancelOnOutput) Write(content []byte) (int, error) {
	writer.cancel()

	return len(content), nil
}

func TestExecuteCancellation(t *testing.T) {
	inputs := executionInputs(t, "wait")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, err := initialization.Execute(ctx, inputs, initialization.NoDecision, cancelOnOutput{cancel: cancel}, nil)
	if !errors.Is(err, context.Canceled) || savedAttempt(t, inputs).Status != initialization.Failed {
		t.Fatalf("cancellation did not return context error and save failure: %v", err)
	}

	if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err == nil {
		t.Fatal("canceled execution allowed implicit retry")
	}

	inputs = executionInputs(t, "success")
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if _, err := initialization.Execute(ctx, inputs, initialization.NoDecision, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("already canceled execution = %v", err)
	}

	if _, err := os.Stat(filepath.Join(inputs.RepositoryRoot, ".openlune")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("already canceled execution created state: %v", err)
	}
}

func TestExecutePublicationFailurePreservesStartedAttempt(t *testing.T) {
	for _, mode := range []string{"edit-success", "edit-failure"} {
		t.Run(mode, func(t *testing.T) {
			inputs := executionInputs(t, mode)
			_, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil)
			if err == nil || !strings.Contains(err.Error(), "save ") || !strings.Contains(err.Error(), "changed since review") {
				t.Fatalf("publication failure was not reported: %v", err)
			}

			if mode == "edit-failure" {
				var exitError *exec.ExitError

				if !errors.As(err, &exitError) || exitError.ExitCode() != 17 {
					t.Fatalf("publication failure lost command failure: %v", err)
				}
			} else if !strings.Contains(err.Error(), "initializer exited successfully") {
				t.Fatalf("publication failure did not describe completed execution: %v", err)
			}

			if savedAttempt(t, inputs).Status != initialization.Started {
				t.Fatal("publication failure did not retain interrupted attempt")
			}

			inputs.Declaration.Arguments[2] = "success"
			if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err == nil {
				t.Fatal("interrupted attempt allowed implicit retry")
			}

			if _, err := initialization.Execute(t.Context(), inputs, initialization.Retry, nil, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExecuteRejectsUnsafeOrInvalidStateBeforeRunning(t *testing.T) {
	for _, target := range []string{".openlune", ".openlune/initialization", ".openlune/initialization/repository-index.json", "malformed", "other-server"} {
		t.Run(target, func(t *testing.T) {
			inputs := executionInputs(t, "success")
			attemptPath, err := initialization.AttemptPath(inputs.ServerID)
			if err != nil {
				t.Fatal(err)
			}

			if target == "malformed" || target == "other-server" {
				content := []byte("invalid JSON")
				if target == "other-server" {
					attempt, err := initialization.NewAttempt(inputs)
					if err != nil {
						t.Fatal(err)
					}

					attempt.ServerID = "another-server"
					content, err = attempt.Encode()
					if err != nil {
						t.Fatal(err)
					}
				}

				if err := os.MkdirAll(filepath.Join(inputs.RepositoryRoot, filepath.Dir(attemptPath)), 0700); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(filepath.Join(inputs.RepositoryRoot, attemptPath), content, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				link := filepath.Join(inputs.RepositoryRoot, target)
				if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
					t.Fatal(err)
				}

				if err := os.Symlink(t.TempDir(), link); err != nil {
					if errors.Is(err, syscall.Errno(1314)) {
						t.Skip("symlink creation requires Windows Developer Mode or privilege")
					}
					t.Fatal(err)
				}
			}

			if _, err := initialization.Execute(t.Context(), inputs, initialization.Retry, nil, nil); err == nil {
				t.Fatal("unsafe or invalid state allowed execution")
			}

			if _, err := os.Stat(filepath.Join(inputs.RepositoryRoot, "effects.json")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("initializer ran before state validation: %v", err)
			}
		})
	}
}

func TestExecuteEmptyEnvironment(t *testing.T) {
	t.Setenv("OPENLUNE_MUST_NOT_INHERIT", "parent-only")
	inputs := executionInputs(t, "success")
	inputs.Environment = nil
	if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(inputs.RepositoryRoot, "effects.json"))
	if err != nil {
		t.Fatal(err)
	}

	var evidence executionEvidence

	if err := json.Unmarshal(content, &evidence); err != nil {
		t.Fatal(err)
	}

	if environment := withoutWindowsSystemRoot(evidence.Environment); len(environment) != 0 {
		t.Fatalf("empty environment inherited process values: %q", environment)
	}
}

// Go's os/exec adds SYSTEMROOT to every Windows child because programs cannot
// start reliably without it. It is not an inherited or declared value.
func withoutWindowsSystemRoot(environment []string) []string {
	if runtime.GOOS != "windows" {
		return environment
	}

	return slices.DeleteFunc(environment, func(entry string) bool {
		return strings.HasPrefix(entry, "SYSTEMROOT=")
	})
}

func TestExecuteRerunReplacesPreviousSuccess(t *testing.T) {
	inputs := executionInputs(t, "success")
	if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err != nil {
		t.Fatal(err)
	}

	attemptPath, err := initialization.AttemptPath(inputs.ServerID)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filepath.Join(inputs.RepositoryRoot, attemptPath), 0640); err != nil {
		t.Fatal(err)
	}

	// Forced unchanged reruns remain possible, and the writer preserves modes.
	if _, err := initialization.Execute(t.Context(), inputs, initialization.Rerun, nil, nil); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(inputs.RepositoryRoot, attemptPath))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0640 {
		t.Fatalf("rerun changed saved permissions: %v", err)
	}

	inputs.Declaration.Arguments[2] = "failure"
	if _, err := initialization.Execute(t.Context(), inputs, initialization.Rerun, nil, nil); err == nil {
		t.Fatal("failed rerun succeeded")
	}

	inputs.Declaration.Arguments[2] = "success"
	if _, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil); err == nil {
		t.Fatal("returning to earlier successful inputs bypassed retry")
	}

	if savedAttempt(t, inputs).Status != initialization.Failed {
		t.Fatal("failed rerun retained earlier success")
	}
}

func TestExecuteExecutableFailures(t *testing.T) {
	for _, mode := range []string{"missing", "directory", "not-executable", "invalid-format"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "not-executable" {
				requirePOSIXFixture(t, "requires POSIX execute bits")
			}
			inputs := executionInputs(t, "success")
			inputs.Executable = filepath.Join(inputs.RepositoryRoot, "initializer")
			inputs.Declaration.Command = inputs.Executable
			if mode == "directory" {
				if err := os.Mkdir(inputs.Executable, 0700); err != nil {
					t.Fatal(err)
				}
			} else if mode != "missing" {
				permissions := os.FileMode(0700)
				if mode == "not-executable" {
					permissions = 0600
				}

				if err := os.WriteFile(inputs.Executable, []byte("invalid executable format"), permissions); err != nil {
					t.Fatal(err)
				}
			}

			_, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil)
			if err == nil {
				t.Fatal("invalid executable succeeded")
			}

			if mode == "invalid-format" {
				if savedAttempt(t, inputs).Status != initialization.Failed || !strings.Contains(err.Error(), "process did not start") {
					t.Fatalf("start failure did not save failure or explain the operation: %v", err)
				}
			} else if _, err := os.Stat(filepath.Join(inputs.RepositoryRoot, ".openlune")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid executable created attempt state before preflight: %v", err)
			}
		})
	}
}

func TestExecuteStartedPublicationFailure(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX directory permissions")

	if os.Geteuid() == 0 {
		t.Skip("filesystem permission failure requires an unprivileged user")
	}

	inputs := executionInputs(t, "success")
	if err := os.Chmod(inputs.RepositoryRoot, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(inputs.RepositoryRoot, 0700); err != nil {
			t.Error(err)
		}
	})

	_, err := initialization.Execute(t.Context(), inputs, initialization.NoDecision, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "save started") || !strings.Contains(err.Error(), "initializer did not run") {
		t.Fatalf("started publication failure = %v", err)
	}

	if _, err := os.Stat(filepath.Join(inputs.RepositoryRoot, "effects.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("initializer ran before attempt publication: %v", err)
	}
}

func requirePOSIXFixture(t *testing.T, reason string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
