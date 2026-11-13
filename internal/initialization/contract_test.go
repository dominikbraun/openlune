package initialization_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/initialization"
)

func externalInputs() initialization.Inputs {
	return initialization.Inputs{
		ServerID:       "repository-index",
		RepositoryRoot: "/workspace/repository",
		Declaration: initialization.Declaration{
			Command:     "indexer",
			Arguments:   []string{"init", "", "${literal}", "a; b", "$(no-shell)"},
			Environment: map[string]string{"LITERAL": "${not-expanded}"},
		},
		Executable: "/opt/tools/indexer",
		Environment: map[string]string{
			"PATH":    "/opt/tools:/usr/bin:/bin",
			"HOME":    "/home/contributor",
			"LITERAL": "${not-expanded}",
		},
	}
}

func successfulAttempt(t *testing.T, inputs initialization.Inputs) initialization.Attempt {
	t.Helper()
	attempt, err := initialization.NewAttempt(inputs)
	if err != nil {
		t.Fatal(err)
	}

	attempt.Status = initialization.Succeeded

	return attempt
}

func TestAttemptMatching(t *testing.T) {
	for _, test := range []struct {
		name           string
		installationID string
		change         func(*initialization.Inputs)
	}{
		{
			name: "repository root",
			change: func(inputs *initialization.Inputs) {
				inputs.RepositoryRoot = "/workspace/other"
			},
		},
		{
			name: "declared command",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Command = "another-indexer"
			},
		},
		{
			name: "selected executable",
			change: func(inputs *initialization.Inputs) {
				inputs.Executable = "/other/indexer"
			},
		},
		{
			name: "argument value",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Arguments[0] = "reindex"
			},
		},
		{
			name: "argument order",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Arguments[0], inputs.Declaration.Arguments[1] = inputs.Declaration.Arguments[1], inputs.Declaration.Arguments[0]
			},
		},
		{
			name: "empty argument removed",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Arguments = []string{"init", "${literal}", "a; b", "$(no-shell)"}
			},
		},
		{
			name: "literal environment",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Environment["LITERAL"] = "changed"
				inputs.Environment["LITERAL"] = "changed"
			},
		},
		{
			name:           "managed environment",
			installationID: strings.Repeat("a", 64),
			change: func(inputs *initialization.Inputs) {
				inputs.Environment["HOME"] = "/other/home"
			},
		},
		{
			name: "environment omission differs from empty value",
			change: func(inputs *initialization.Inputs) {
				inputs.ServerEnvironment = map[string]string{"EXTRA": ""}
			},
		},
		{
			name: "managed installation",
			change: func(inputs *initialization.Inputs) {
				inputs.InstallationID = strings.Repeat("a", 64)
			},
		},
		{
			name:           "replaced managed installation",
			installationID: strings.Repeat("a", 64),
			change: func(inputs *initialization.Inputs) {
				inputs.InstallationID = strings.Repeat("b", 64)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputs := externalInputs()
			inputs.InstallationID = test.installationID
			attempt := successfulAttempt(t, inputs)
			test.change(&inputs)
			requirement, err := initialization.Assess(inputs, &attempt)
			if err != nil || requirement != initialization.RerunRequired {
				t.Fatalf("Assess = %q, %v; want rerun", requirement, err)
			}
		})
	}
}

func TestVersionTwoInputDigest(t *testing.T) {
	digest, err := externalInputs().Digest()
	if err != nil {
		t.Fatal(err)
	}

	// Changing encoding invalidates saved successes. Change the contract version
	// deliberately instead of silently changing the identity of version-2 inputs.
	const expected = "dcad42f63ed486e9b43a04c2a9af217736bf8e627e7fa4d86d4a61b56a247eb0"
	if digest != expected {
		t.Fatalf("version-2 digest = %q, want %q", digest, expected)
	}
}

func TestFreshSuccessAndUnsuccessfulAttempts(t *testing.T) {
	inputs := externalInputs()
	attempt := successfulAttempt(t, inputs)

	for _, test := range []struct {
		name    string
		status  initialization.AttemptStatus
		missing bool
		changed bool
		want    initialization.Requirement
	}{
		{
			name:    "fresh",
			missing: true,
			want:    initialization.Fresh,
		},
		{
			name:   "unchanged success",
			status: initialization.Succeeded,
			want:   initialization.Unchanged,
		},
		{
			name:   "failed",
			status: initialization.Failed,
			want:   initialization.RetryRequired,
		},
		{
			name:   "interrupted",
			status: initialization.Started,
			want:   initialization.RetryRequired,
		},
		{
			name:    "changed after failure",
			status:  initialization.Failed,
			changed: true,
			want:    initialization.RetryRequired,
		},
		{
			name:    "changed after interruption",
			status:  initialization.Started,
			changed: true,
			want:    initialization.RetryRequired,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			previous := attempt
			previous.Status = test.status
			previousPointer := &previous
			if test.missing {
				previousPointer = nil
			}

			current := externalInputs()
			if test.changed {
				current.Declaration.Arguments[0] = "changed"
			}

			requirement, err := initialization.Assess(current, previousPointer)
			if err != nil || requirement != test.want {
				t.Fatalf("Assess = %q, %v; want %q", requirement, err, test.want)
			}
		})
	}
}

func TestDigestNormalizesOnlyEquivalentCollections(t *testing.T) {
	inputs := externalInputs()
	inputs.Declaration.Arguments = nil
	inputs.Declaration.Environment = nil
	inputs.Environment = nil
	before, err := inputs.Digest()
	if err != nil {
		t.Fatal(err)
	}

	inputs.Declaration.Arguments = []string{}
	inputs.Declaration.Environment = map[string]string{}
	inputs.Environment = map[string]string{}
	after, err := inputs.Digest()
	if err != nil || before != after {
		t.Fatalf("omitted and empty collections differ: %q / %q, %v", before, after, err)
	}

	inputs = externalInputs()
	before, err = inputs.Digest()
	if err != nil {
		t.Fatal(err)
	}

	inputs.Environment = map[string]string{
		"LITERAL": "${not-expanded}",
		"HOME":    "/home/contributor",
		"PATH":    "/opt/tools:/usr/bin:/bin",
	}
	after, err = inputs.Digest()
	if err != nil || before != after {
		t.Fatalf("environment map order changed digest: %q / %q, %v", before, after, err)
	}
}

func TestMatchingDoesNotChangeInputsOrAttempt(t *testing.T) {
	inputs, expected := externalInputs(), externalInputs()
	attempt := successfulAttempt(t, inputs)
	previous := attempt

	for range 2 { // A second client supplies the same client-independent inputs.
		requirement, err := initialization.Assess(inputs, &attempt)
		if err != nil || requirement != initialization.Unchanged {
			t.Fatalf("unchanged client-independent inputs = %q, %v", requirement, err)
		}
	}

	if !reflect.DeepEqual(inputs, expected) || attempt != previous {
		t.Fatal("matching changed caller-owned inputs or attempt")
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*initialization.Inputs)
	}{
		{
			name: "repository root",
			change: func(inputs *initialization.Inputs) {
				inputs.RepositoryRoot = "relative"
			},
		},
		{
			name: "server ID",
			change: func(inputs *initialization.Inputs) {
				inputs.ServerID = "../server"
			},
		},
		{
			name: "blank command",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Command = " "
			},
		},
		{
			name: "relative command path",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Command = "./indexer"
			},
		},
		{
			name: "managed absolute command",
			change: func(inputs *initialization.Inputs) {
				inputs.InstallationID = strings.Repeat("a", 64)
				inputs.Declaration.Command = "/bin/indexer"
			},
		},
		{
			name: "argument NUL",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Arguments = []string{"a\x00b"}
			},
		},
		{
			name: "argument invalid UTF-8",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Arguments = []string{string([]byte{0xff})}
			},
		},
		{
			name: "environment name",
			change: func(inputs *initialization.Inputs) {
				inputs.Declaration.Environment["A=B"] = "value"
			},
		},
		{
			name: "effective environment NUL",
			change: func(inputs *initialization.Inputs) {
				inputs.Environment["NUL"] = "a\x00b"
			},
		},
		{
			name: "managed reserved variable",
			change: func(inputs *initialization.Inputs) {
				inputs.InstallationID = strings.Repeat("a", 64)
				inputs.Declaration.Environment["HOME"] = "/elsewhere"
			},
		},
		{
			name: "relative selected executable",
			change: func(inputs *initialization.Inputs) {
				inputs.Executable = "indexer"
			},
		},
		{
			name: "unclean selected executable",
			change: func(inputs *initialization.Inputs) {
				inputs.Executable = "/opt/../indexer"
			},
		},
		{
			name: "installation identity",
			change: func(inputs *initialization.Inputs) {
				inputs.InstallationID = "unresolved"
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputs := externalInputs()
			test.change(&inputs)
			if _, err := initialization.NewAttempt(inputs); err == nil {
				t.Fatal("invalid inputs created an attempt")
			}

			if _, err := initialization.Assess(inputs, nil); err == nil {
				t.Fatal("invalid inputs assessed as fresh")
			}
		})
	}
}

func TestInheritedExternalEnvironmentDoesNotChangeReuse(t *testing.T) {
	inputs := externalInputs()
	attempt := successfulAttempt(t, inputs)
	inputs.Environment["TERM_SESSION_ID"] = "new-session"
	inputs.Environment["HOME"] = "/other/home"
	inputs.Environment["EXTRA"] = ""
	delete(inputs.Environment, "PATH")

	if requirement, err := initialization.Assess(inputs, &attempt); err != nil || requirement != initialization.Unchanged {
		t.Fatalf("inherited change = %q, %v", requirement, err)
	}

	inputs.ServerEnvironment = map[string]string{"LITERAL": "server value shadowed by initializer"}
	if requirement, err := initialization.Assess(inputs, &attempt); err != nil || requirement != initialization.RerunRequired {
		t.Fatalf("declared server change = %q, %v", requirement, err)
	}
}

func TestLegacyAttemptMatching(t *testing.T) {
	const legacyDigest = "63760dd62cb7c0ad28889cf512aa4b8f75260cfcd0a856b16af86b6a9acc44e0"
	attempt := initialization.Attempt{
		FormatVersion: 1,
		ServerID:      "repository-index",
		InputDigest:   legacyDigest,
		Status:        initialization.Succeeded,
	}
	inputs := externalInputs()
	if requirement, err := initialization.Assess(inputs, &attempt); err != nil || requirement != initialization.Unchanged {
		t.Fatalf("legacy exact match = %q, %v", requirement, err)
	}

	inputs.Environment["TERM_SESSION_ID"] = "changed"
	if requirement, err := initialization.Assess(inputs, &attempt); err != nil || requirement != initialization.RerunRequired {
		t.Fatalf("legacy cannot prove reuse = %q, %v", requirement, err)
	}

	for _, status := range []initialization.AttemptStatus{initialization.Started, initialization.Failed} {
		attempt.Status = status
		if requirement, err := initialization.Assess(inputs, &attempt); err != nil || requirement != initialization.RetryRequired {
			t.Fatalf("legacy %s = %q, %v", status, requirement, err)
		}
	}
}
