package initialization_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/initialization"
)

func TestAttemptRoundTrip(t *testing.T) {
	inputs := externalInputs()
	attempt, err := initialization.NewAttempt(inputs)
	if err != nil {
		t.Fatal(err)
	}

	if attempt.Status != initialization.Started {
		t.Fatalf("new attempt status = %q", attempt.Status)
	}

	for _, status := range []initialization.AttemptStatus{initialization.Started, initialization.Failed, initialization.Succeeded} {
		attempt.Status = status
		content, err := attempt.Encode()
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := initialization.DecodeAttempt(content)
		if err != nil || decoded != attempt {
			t.Fatalf("attempt round trip = %#v, %v", decoded, err)
		}

		if bytes.Contains(content, []byte("not-expanded")) || bytes.Contains(content, []byte("/home/contributor")) {
			t.Fatal("attempt contains literal or inherited environment values")
		}
	}

	path, err := initialization.AttemptPath(inputs.ServerID)
	if err != nil || path != ".openlune/initialization/repository-index.json" {
		t.Fatalf("attempt path = %q, %v", path, err)
	}
}

func TestInvalidAttemptsNeverBecomeFreshWork(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*initialization.Attempt)
	}{
		{
			name: "version",
			change: func(attempt *initialization.Attempt) {
				attempt.FormatVersion = 4
			},
		},
		{
			name: "server ID",
			change: func(attempt *initialization.Attempt) {
				attempt.ServerID = "../server"
			},
		},
		{
			name: "input digest",
			change: func(attempt *initialization.Attempt) {
				attempt.InputDigest = strings.Repeat("A", 64)
			},
		},
		{
			name: "missing digest",
			change: func(attempt *initialization.Attempt) {
				attempt.InputDigest = ""
			},
		},
		{
			name: "status",
			change: func(attempt *initialization.Attempt) {
				attempt.Status = "unknown"
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputs := externalInputs()
			attempt := successfulAttempt(t, inputs)
			test.change(&attempt)
			if _, err := attempt.Encode(); err == nil {
				t.Fatal("invalid attempt encoded successfully")
			}

			if _, err := initialization.Assess(inputs, &attempt); err == nil {
				t.Fatal("invalid attempt assessed successfully")
			}
		})
	}

	inputs := externalInputs()
	attempt := successfulAttempt(t, inputs)
	inputs.ServerID = "other-server"
	if _, err := initialization.Assess(inputs, &attempt); err == nil || !strings.Contains(err.Error(), "other-server") {
		t.Fatalf("attempt for another server = %v", err)
	}

	for _, id := range []string{"", "../server", "a/b", `a\b`, "Upper", "nul.txt", "trailing.", "trailing ", "a\x01b"} {
		if _, err := initialization.AttemptPath(id); err == nil {
			t.Fatalf("accepted attempt path for %q", id)
		}
	}
}

func TestDecodeRejectsMalformedAttempt(t *testing.T) {
	attempt := successfulAttempt(t, externalInputs())
	content, err := attempt.Encode()
	if err != nil {
		t.Fatal(err)
	}

	for _, content := range [][]byte{
		nil,
		[]byte("null"),
		[]byte("{}"),
		[]byte(`{"version":3`),
		append(bytes.Clone(content), []byte(" {}")...),
		bytes.Replace(content, []byte(`"version": 3`), []byte(`"version": 3, "client": "copilot"`), 1),
		bytes.Replace(content, []byte(`"status": "succeeded"`), []byte(`"status": null`), 1),
	} {
		decoded, err := initialization.DecodeAttempt(content)
		if err == nil || decoded != (initialization.Attempt{}) {
			t.Fatalf("DecodeAttempt(%s) = %#v, %v; want empty attempt and error", content, decoded, err)
		}
	}
}

func TestExplicitDecisions(t *testing.T) {
	allowed := map[initialization.Requirement]map[initialization.Decision]initialization.Action{
		initialization.Fresh: {
			initialization.NoDecision: initialization.Run,
		},
		initialization.Unchanged: {
			initialization.NoDecision: initialization.Reuse,
			initialization.Rerun:      initialization.Run,
		},
		initialization.RerunRequired: {
			initialization.Rerun: initialization.Run,
		},
		initialization.RetryRequired: {
			initialization.Retry: initialization.Run,
		},
	}

	for _, requirement := range []initialization.Requirement{initialization.Fresh, initialization.Unchanged, initialization.RerunRequired, initialization.RetryRequired, "unknown"} {
		for _, decision := range []initialization.Decision{initialization.NoDecision, initialization.Retry, initialization.Rerun, "unknown"} {
			want, permitted := allowed[requirement][decision]
			action, err := requirement.Authorize(decision)
			if permitted {
				if err != nil || action != want {
					t.Fatalf("%q with %q = %q, %v; want %q", requirement, decision, action, err, want)
				}
			} else if err == nil || action != "" {
				t.Fatalf("%q with %q = %q, %v; want refusal", requirement, decision, action, err)
			}
		}
	}
}
