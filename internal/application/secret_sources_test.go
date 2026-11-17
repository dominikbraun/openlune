package application_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/verification"
)

type launchSecrets struct {
	value string
	err   error
	reads int
}

func (store *launchSecrets) Get(name string) (string, error) {
	store.reads++
	if name != "github-token" {
		return "", credentialstore.ErrNotFound
	}

	return store.value, store.err
}

func (*launchSecrets) Set(string, string) error { panic("runtime wrote credential store") }
func (*launchSecrets) Delete(string) error      { panic("runtime deleted credential") }

func TestSecretSourcesStayAtTheLaunchBoundary(t *testing.T) {
	requirePOSIXFixture(t, "server fixture requires a POSIX shell")

	const sentinel = "os-store-credential-sentinel-${literal}; $(literal)"
	const serverBody = `#!/bin/sh
if [ "${1-}" = init ]; then
  test "${TOKEN+x}" != x || exit 31
  exit 0
fi
test "${TOKEN+x}" = x || exit 32
if [ "$TOKEN" = rejected-credential ]; then
  printf '%s\n' 'server-rejected' >&2
  exit 33
fi
printf '%s\n' "$TOKEN" "$LITERAL"
exec /bin/cat
`

	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprintf("managed=%t", managed), func(t *testing.T) {
			t.Setenv("OPENLUNE_MISSING_BEFORE_SECRET", "")
			if err := os.Unsetenv("OPENLUNE_MISSING_BEFORE_SECRET"); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TOKEN", "")
			if err := os.Unsetenv("TOKEN"); err != nil {
				t.Fatal(err)
			}

			root, planner := mcpFixture(t, "")
			command := filepath.Join(root, "server")
			install := ""
			if managed {
				command = "server"
				install = "    install: {tools: [{tool: fixture, version: candidate-channel}]}\n"
			} else {
				write(t, root, "server", []byte(serverBody))
				if err := os.Chmod(command, 0700); err != nil {
					t.Fatal(err)
				}
			}

			manifest := fmt.Sprintf(`version: "0.1"
mcp:
  server:
    transport: stdio
    command: %s
    env: {LITERAL: 'secret:literal'}
    envFrom: {TOKEN: ["env:OPENLUNE_MISSING_BEFORE_SECRET", "secret:github-token", "secret:never-read"]}
    initialize:
      command: %s
      args: [init]
%s`, command, command, install)
			write(t, root, "openlune/manifest.yaml", []byte(manifest))
			script := strings.Replace(workflowMise, "printf '%s\\n' \"$LITERAL\" \"$PWD\"\nexec /bin/cat\n", strings.TrimPrefix(serverBody, "#!/bin/sh\n"), 1)
			provisioner, calls := workflowProvisioner(t, root, script)
			service := application.Service{
				Planner:        planner,
				ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
			}
			request := request(root, client.Copilot)
			request.Confirm = approved
			result, err := service.Apply(ctx, request)
			if err != nil || result.Initialized != 1 {
				t.Fatalf("apply without credential = %#v / %v", result, err)
			}

			for _, selected := range []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.Cursor} {
				planned := plan(t, planner, root, selected)
				if strings.Contains(fmt.Sprintf("%#v", planned), sentinel) {
					t.Fatal("credential reached plan")
				}

				request.Client = selected
				if repeated, err := service.Apply(ctx, request); err != nil || repeated.Installed != 0 || repeated.Initialized != 0 {
					t.Fatalf("client reuse = %#v / %v", repeated, err)
				}

				if _, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
					RepositoryRoot: root,
					Client:         selected,
				}); err != nil {
					t.Fatal(err)
				}
			}

			root, err = filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}

			before := fileMetadata(t, root)
			store := &launchSecrets{err: credentialstore.ErrNotFound}
			runner := mcp.Runner{Secrets: store}
			var output, diagnostics bytes.Buffer
			for _, value := range []string{"inherited credential", ""} {
				t.Setenv("OPENLUNE_MISSING_BEFORE_SECRET", value)
				output.Reset()
				if err := runner.Run(ctx, root, "server", strings.NewReader("protocol\n"), &output, &diagnostics); err != nil {
					t.Fatal(err)
				}

				if store.reads != 0 || output.String() != value+"\nsecret:literal\nprotocol\n" || diagnostics.Len() != 0 {
					t.Fatalf("env-first launch queried store or changed protocol: reads=%d, %q / %q", store.reads, &output, &diagnostics)
				}
			}

			if err := os.Unsetenv("OPENLUNE_MISSING_BEFORE_SECRET"); err != nil {
				t.Fatal(err)
			}

			output.Reset()

			for _, failure := range []error{credentialstore.ErrNotFound, errors.New(sentinel), credentialstore.ErrUnavailable} {
				store.err = failure
				err := runner.Run(ctx, root, "server", nil, &output, &diagnostics)
				if err == nil || !strings.Contains(err.Error(), "server") || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), "github-token") || strings.Contains(err.Error(), sentinel) || output.Len() != 0 || diagnostics.Len() != 0 {
					t.Fatalf("credential failure = %v / %q / %q", err, &output, &diagnostics)
				}
			}

			store.err = nil
			for _, value := range []string{sentinel, "", "rotated-" + sentinel} {
				store.value = value
				output.Reset()
				reads := store.reads
				if err := runner.Run(ctx, root, "server", strings.NewReader("protocol\n"), &output, &diagnostics); err != nil {
					t.Fatal(err)
				}

				if store.reads != reads+1 {
					t.Fatal("looked up a later source after success")
				}
				if output.String() != value+"\nsecret:literal\nprotocol\n" || diagnostics.Len() != 0 {
					t.Fatalf("secret injection changed protocol: %q / %q", &output, &diagnostics)
				}

				if _, exists := os.LookupEnv("TOKEN"); exists {
					t.Fatal("secret set process-wide environment")
				}
			}

			store.value = "rejected-credential"
			output.Reset()
			readsBeforeRejection := store.reads
			err = runner.Run(ctx, root, "server", nil, &output, &diagnostics)
			if err == nil || !strings.Contains(err.Error(), "MCP server") || strings.Contains(err.Error(), store.value) || store.reads != readsBeforeRejection+1 || output.Len() != 0 || diagnostics.String() != "server-rejected\n" {
				t.Fatalf("rejected credential retried or leaked: reads=%d, err=%v, %q / %q", store.reads-readsBeforeRejection, err, &output, &diagnostics)
			}

			diagnostics.Reset()

			store.value = sentinel + "\x00"
			output.Reset()
			if err := runner.Run(ctx, root, "server", nil, &output, &diagnostics); err == nil || strings.Contains(err.Error(), sentinel) || output.Len() != 0 {
				t.Fatalf("invalid secret = %v", err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
			if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}

				content, err := os.ReadFile(path)
				if err != nil {
					return err
				}

				if bytes.Contains(content, []byte(sentinel)) {
					t.Errorf("credential reached file %s", path)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if *calls != result.Installed {
				t.Fatal("runtime accessed mise")
			}

			reads := store.reads
			if managed {
				if err := os.RemoveAll(filepath.Join(mcp.Storage(root), "installations")); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(command); err != nil {
				t.Fatal(err)
			}

			if err := runner.Run(context.Background(), root, "server", nil, &output, &diagnostics); err == nil || store.reads != reads {
				t.Fatal("credential read before executable validation")
			}
		})
	}
}
