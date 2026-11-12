package adapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
)

// Check the reference files against documented formats. These tests do not run
// clients, check discovery or prove that capability restrictions are enforced.
func TestVersionAttributedNativeReferenceFixtures(t *testing.T) {
	for _, id := range []client.ID{client.CopilotCLI, client.ClaudeCode} {
		t.Run(string(id), func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PATH", "")
			version := "1.0.107"
			tools := []string{"read", "search"}

			if id == client.ClaudeCode {
				version = "2.1.318"
				tools = []string{"Read", "Glob", "Grep"}
			}

			if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata/compatibility", string(id), version))); err != nil {
				t.Fatal(err)
			}

			if err := os.CopyFS(root, os.DirFS("../../examples/offline")); err != nil {
				t.Fatal(err)
			}

			var evidence struct {
				Client                client.ID `json:"client"`
				ClientVersion         string    `json:"clientVersion"`
				ReviewedOn            string    `json:"reviewedOn"`
				Status                string    `json:"status"`
				OS                    string    `json:"os"`
				Arch                  string    `json:"arch"`
				ExecutionContext      string    `json:"executionContext"`
				SourceURLs            []string  `json:"sourceURLs"`
				InstructionPath       string    `json:"instructionPath"`
				AgentDirectory        string    `json:"agentDirectory"`
				CandidateTools        []string  `json:"candidateTools"`
				RequestedCapabilities []string  `json:"requestedCapabilities"`
				Limitations           []string  `json:"limitations"`
			}
			content := readFixture(t, root, "evidence.json")
			decoder := json.NewDecoder(bytes.NewReader(content))
			decoder.DisallowUnknownFields()

			if err := decoder.Decode(&evidence); err != nil {
				t.Fatal(err)
			}

			if evidence.Client != id || evidence.ClientVersion != version || evidence.ReviewedOn != "2026-11-08" || !strings.Contains(evidence.Status, "runtime unqualified") || evidence.OS == "" || evidence.Arch == "" || evidence.ExecutionContext == "" || len(evidence.SourceURLs) < 3 || len(evidence.Limitations) == 0 {
				t.Fatalf("missing version/context/provenance/limitations: %#v", evidence)
			}

			if !reflect.DeepEqual(evidence.CandidateTools, tools) || !reflect.DeepEqual(evidence.RequestedCapabilities, []string{"files.read", "files.find", "files.search"}) {
				t.Fatalf("unexpected candidate mapping: %#v", evidence)
			}

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err != nil {
				t.Fatal(err)
			}

			setup, err := document.Resolve(id)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(readFixture(t, root, evidence.InstructionPath), setup.Instructions.Source.Content) {
				t.Fatal("native instruction fixture differs from source bytes")
			}

			for _, scenario := range []string{"reviewer", "inherited", "empty"} {
				filename := scenario + ".agent.md"

				if id == client.ClaudeCode {
					filename = scenario + ".md"
				}

				native := string(readFixture(t, root, filepath.Join(evidence.AgentDirectory, filename)))
				frontmatter, body, found := strings.Cut(strings.TrimPrefix(native, "---\n"), "\n---\n")

				if !strings.HasPrefix(native, "---\n") || !found || strings.TrimSpace(body) != strings.TrimSpace(string(setup.Agents["reviewer"].Instructions.Content)) {
					t.Fatalf("invalid native frontmatter/body for %s", scenario)
				}

				var metadata struct {
					Name        string   `yaml:"name"`
					Description string   `yaml:"description"`
					Tools       []string `yaml:"tools"`
					Model       *string  `yaml:"model"`
					Effort      *string  `yaml:"effort"`
				}
				decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
				decoder.KnownFields(true)

				if err := decoder.Decode(&metadata); err != nil {
					t.Fatal(err)
				}

				if metadata.Name != scenario || metadata.Description != setup.Agents["reviewer"].Description || metadata.Model != nil || metadata.Effort != nil {
					t.Fatalf("unexpected native settings for %s: %#v", scenario, metadata)
				}

				switch scenario {
				case "reviewer":
					if !reflect.DeepEqual(metadata.Tools, tools) {
						t.Fatalf("reviewer tools = %v", metadata.Tools)
					}
				case "inherited":
					if metadata.Tools != nil {
						t.Fatal("omitted tools lost inheritance")
					}
				case "empty":
					if metadata.Tools == nil || len(metadata.Tools) != 0 {
						t.Fatal("explicit empty tools became omission")
					}
				}
			}

			entries, err := os.ReadDir(home)
			if err != nil || len(entries) != 0 {
				t.Fatalf("fixture checks changed home: %v", err)
			}
		})
	}
}

func readFixture(t *testing.T, root, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}

	return content
}
