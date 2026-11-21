package manifest_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestMCPToolExposurePreservesNativeChoices(t *testing.T) {
	for _, test := range []struct {
		name  string
		field string
		want  []string
	}{
		{name: "omitted"},
		{
			name:  "no tools",
			field: "    tools: []\n",
			want:  []string{},
		},
		{
			name:  "all tools",
			field: "    tools: ['*']\n",
			want:  []string{"*"},
		},
		{
			name:  "literal repeated tools",
			field: "    tools: [search.v2, search.v2, future-tool]\n",
			want:  []string{"search.v2", "search.v2", "future-tool"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: stdio\n    command: server\n"+test.field)
			document := load(t, root, "")
			setup, err := document.Resolve(client.Copilot)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(setup.MCP["server"].Tools, test.want) {
				t.Fatalf("native tool exposure = %#v, want %#v", setup.MCP["server"].Tools, test.want)
			}
		})
	}
}

func TestMCPDeclarationsCopyChoicesAndMultipleRequirements(t *testing.T) {
	root := t.TempDir()
	write(t, root, manifest.DefaultPath, `version: "0.1"
mcp:
  managed:
    name: native-name
    transport: stdio
    command: future-command
    args: ["", '${literal}', --stdio]
    env: {LITERAL: '${not-expanded}', SOURCE_LIKE: 'env:foo'}
    envFrom: {TOKEN: "env:OPENLUNE_SOURCE"}
    tools: []
    initialize:
      command: future-initializer
      args: [init, '']
      env: {MODE: '${literal}'}
    install:
      tools:
        - {tool: runtime-one, version: candidate}
        - {tool: runtime-two, version: '>=3'}
        - {tool: 'future:package', version: latest}
      env: {NPM_CONFIG_REGISTRY: '${not-expanded}', EMPTY: ''}
      envFrom: {NPM_TOKEN: [env:ACME_NPM_TOKEN, secret:acme-npm]}
  external:
    transport: stdio
    command: user-command
    initialize: null
`)
	document := load(t, root, manifest.DefaultPath)
	setup, err := document.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}

	managed, external := setup.MCP["managed"], setup.MCP["external"]
	if len(managed.Install.Tools) != 3 || managed.Tools == nil || external.Tools != nil || external.Install != nil || external.Name != "external" || managed.Name != "native-name" || managed.Arguments[0] != "" {
		t.Fatalf("lost MCP declaration distinctions: %#v / %#v", managed, external)
	}

	managed.Install.Tools[0].Version = "changed"
	managed.Arguments[1] = "changed"
	managed.Environment["LITERAL"] = "changed"
	managed.EnvironmentFrom["TOKEN"][0] = "env:CHANGED"
	managed.Install.Environment["NPM_CONFIG_REGISTRY"] = "changed"
	managed.Install.EnvironmentFrom["NPM_TOKEN"][0] = "env:CHANGED"
	managed.Initialize.Arguments[0] = "changed"
	managed.Initialize.Environment["MODE"] = "changed"
	setup.MCP["external"] = managed
	fresh, err := document.Resolve(client.ClaudeCode)
	if err != nil || fresh.MCP["managed"].Install.Tools[0].Version != "candidate" || fresh.MCP["managed"].Arguments[1] != "${literal}" || fresh.MCP["managed"].Environment["LITERAL"] != "${not-expanded}" || fresh.MCP["managed"].Environment["SOURCE_LIKE"] != "env:foo" || fresh.MCP["external"].Install != nil || fresh.MCP["managed"].EnvironmentFrom["TOKEN"][0] != "env:OPENLUNE_SOURCE" {
		t.Fatalf("resolved MCP declarations alias manifest data: %#v %v", fresh, err)
	}

	install := fresh.MCP["managed"].Install
	if install.Environment["NPM_CONFIG_REGISTRY"] != "${not-expanded}" || install.Environment["EMPTY"] != "" || len(install.Environment) != 2 || !reflect.DeepEqual(install.EnvironmentFrom["NPM_TOKEN"], spec.EnvironmentSources{"env:ACME_NPM_TOKEN", "secret:acme-npm"}) {
		t.Fatalf("install environment lost or aliases manifest data: %#v", install)
	}

	if fresh.MCP["managed"].Initialize.Arguments[0] != "init" || fresh.MCP["managed"].Initialize.Environment["MODE"] != "${literal}" || fresh.MCP["external"].Initialize != nil {
		t.Fatal("initialization choices alias manifest data or lost null omission")
	}
}

func TestInvalidMCPDeclarations(t *testing.T) {
	for _, test := range []struct {
		name   string
		server string
		want   string
	}{
		{
			name:   "transport",
			server: "transport: unknown\n    command: server",
			want:   "transport must be stdio or http",
		},
		{
			name:   "missing HTTP URL",
			server: "transport: http",
			want:   "url must be nonblank",
		},
		{
			name:   "blank HTTP URL",
			server: "transport: http\n    url: ' '",
			want:   "url must be nonblank",
		},
		{
			name:   "NUL in HTTP URL",
			server: "transport: http\n    url: \"https://example.com/\\0\"",
			want:   "without NUL",
		},
		{
			name:   "stdio with URL",
			server: "transport: stdio\n    command: server\n    url: https://example.com/mcp",
			want:   "url applies only to HTTP",
		},
		{
			name:   "missing command",
			server: "transport: stdio",
			want:   "command",
		},
		{
			name:   "managed relative executable",
			server: "transport: stdio\n    command: ./server\n    install: {tools: [{tool: fixture, version: latest}]}",
			want:   "must name an installed executable",
		},
		{
			name:   "empty install",
			server: "transport: stdio\n    command: server\n    install: {tools: []}",
			want:   "at least one managed tool",
		},
		{
			name:   "duplicate requirements",
			server: "transport: stdio\n    command: server\n    install: {tools: [{tool: node, version: latest}, {tool: node, version: '24'}]}",
			want:   "duplicate tool",
		},
		{
			name:   "managed environment",
			server: "transport: stdio\n    command: server\n    env: {PATH: guessed}\n    install: {tools: [{tool: node, version: latest}]}",
			want:   "PATH",
		},
		{
			name:   "blank tool selector",
			server: "transport: stdio\n    command: server\n    tools: [' ']",
			want:   "tools[0]",
		},
		{
			name:   "empty initialization",
			server: "transport: stdio\n    command: server\n    initialize: {}",
			want:   "initialize.command",
		},
		{
			name:   "unknown initialization field",
			server: "transport: stdio\n    command: server\n    initialize: {command: server, shell: true}",
			want:   "field shell",
		},
		{
			name:   "managed relative initialization executable",
			server: "transport: stdio\n    command: server\n    install: {tools: [{tool: fixture, version: latest}]}\n    initialize: {command: ./server}",
			want:   "executable installed by mise",
		},
		{
			name:   "reserved managed initializer environment",
			server: "transport: stdio\n    command: server\n    install: {tools: [{tool: fixture, version: latest}]}\n    initialize: {command: initializer, env: {PATH: /bin}}",
			want:   "PATH",
		},
		{
			name:   "package proposal",
			server: "transport: stdio\n    command: server\n    install: {package: 'npm:package'}",
			want:   "field package",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: \"0.1\"\nmcp:\n  server:\n    "+test.server+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), manifest.DefaultPath) {
				t.Fatalf("error = %v, want %q with manifest path", err, test.want)
			}
		})
	}
}

func TestHTTPDeclarationsPreserveClientURLs(t *testing.T) {
	for _, url := range []string{"https://mcp.atlassian.com/v2/mcp", "http://127.0.0.1:3000/mcp", "http://[::1]:3000/mcp?mode=read", "${MCP_ORIGIN}/mcp"} {
		t.Run(url, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, fmt.Sprintf("version: '0.1'\nmcp:\n  server:\n    transport: http\n    url: %q\n    tools: []\n", url))
			document := load(t, root, "")

			for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
				setup, err := document.Resolve(id)
				if err != nil {
					t.Fatal(err)
				}

				server := setup.MCP["server"]
				if server.Transport != "http" || server.URL != url || server.Tools == nil || len(server.Tools) != 0 {
					t.Fatalf("HTTP declaration changed: %#v", server)
				}
			}
		})
	}
}

func TestHTTPRejectsLocalProcessSettings(t *testing.T) {
	for _, field := range []string{"command: server", "args: [--stdio]", "env: {TOKEN: value}", "envFrom: {TOKEN: env:SOURCE}", "envFrom: {}", "install: {tools: [{tool: node, version: latest}]}", "initialize: {command: setup}"} {
		t.Run(field, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: http\n    url: https://example.com/mcp\n    "+field+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), "mcp.server") || !strings.Contains(err.Error(), "apply only to stdio") {
				t.Fatalf("HTTP local process setting error = %v", err)
			}
		})
	}
}

func TestExternalRelativeExecutableDeclarations(t *testing.T) {
	for _, command := range []string{"./tools/server", "tools/server", "../shared/server"} {
		t.Run(command, func(t *testing.T) {
			root := t.TempDir()

			write(t, root, manifest.DefaultPath, "version: \"0.1\"\nmcp:\n  server:\n    transport: stdio\n    command: "+command+"\n    initialize: {command: "+command+"}\n")

			document := load(t, root, manifest.DefaultPath)
			setup, err := document.Resolve(client.Copilot)
			if err != nil {
				t.Fatal(err)
			}

			server := setup.MCP["server"]

			if server.Command != command || server.Initialize.Command != command {
				t.Fatalf("relative paths changed during declaration loading: %#v", server)
			}
		})
	}
}

func TestInvalidMCPEnvironmentSources(t *testing.T) {
	for _, test := range []struct {
		name  string
		field string
		want  string
	}{
		{
			name:  "empty list",
			field: "envFrom: {TOKEN: []}",
			want:  "nonempty list",
		},
		{
			name:  "null target",
			field: "envFrom: {TOKEN: null}",
			want:  "nonempty list",
		},
		{
			name:  "null entry",
			field: "envFrom: {TOKEN: [env:SOURCE, null]}",
			want:  "cannot unmarshal",
		},
		{
			name:  "nested list",
			field: "envFrom: {TOKEN: [[env:SOURCE]]}",
			want:  "cannot unmarshal",
		},
		{
			name:  "list map",
			field: "envFrom: {TOKEN: [{env: SOURCE}]}",
			want:  "cannot unmarshal",
		},
		{
			name:  "malformed later reference",
			field: "envFrom: {TOKEN: [env:SOURCE, missing]}",
			want:  "env:SOURCE reference",
		},
		{
			name:  "overlap",
			field: "env: {TOKEN: literal}\n    envFrom: {TOKEN: env:SOURCE}",
			want:  "both env and envFrom",
		},
		{
			name:  "missing provider",
			field: "envFrom: {TOKEN: SOURCE}",
			want:  "env:SOURCE reference",
		},
		{
			name:  "unknown provider",
			field: "envFrom: {TOKEN: command:vault}",
			want:  "env:SOURCE reference",
		},
		{
			name:  "nested source",
			field: "envFrom: {TOKEN: {env: SOURCE}}",
			want:  "cannot unmarshal",
		},
		{
			name:  "blank source",
			field: "envFrom: {TOKEN: 'env:'}",
			want:  "source name",
		},
		{
			name:  "blank secret",
			field: "envFrom: {TOKEN: 'secret:'}",
			want:  "secret name",
		},
		{
			name:  "secret line break",
			field: "envFrom: {TOKEN: \"secret:bad\\nname\"}",
			want:  "control characters",
		},
		{
			name:  "secret overlap",
			field: "env: {TOKEN: literal}\n    envFrom: {TOKEN: secret:github-token}",
			want:  "both env and envFrom",
		},
		{
			name:  "managed secret boundary",
			field: "envFrom: {HOME: secret:github-token}\n    install: {tools: [{tool: fixture, version: latest}]}",
			want:  "reserved",
		},
		{
			name:  "invalid source",
			field: "envFrom: {TOKEN: 'env:NOT=NAME'}",
			want:  "source name",
		},
		{
			name:  "invalid target",
			field: "envFrom: {'NOT=NAME': env:SOURCE}",
			want:  "source name",
		},
		{
			name:  "managed boundary",
			field: "envFrom: {HOME: env:SOURCE}\n    install: {tools: [{tool: fixture, version: latest}]}",
			want:  "reserved",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: stdio\n    command: server\n    "+test.field+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "mcp.server") && test.want != "cannot unmarshal" {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestInvalidMCPInstallEnvironment(t *testing.T) {
	for _, test := range []struct {
		name  string
		field string
		want  string
	}{
		{
			name:  "reserved HOME",
			field: "env: {HOME: /personal}",
			want:  "reserved",
		},
		{
			name:  "reserved PATH",
			field: "env: {PATH: /personal/bin}",
			want:  "reserved",
		},
		{
			name:  "reserved mise setting",
			field: "env: {MISE_DATA_DIR: /personal}",
			want:  "reserved",
		},
		{
			name:  "invalid name",
			field: "env: {'NOT=NAME': value}",
			want:  "invalid",
		},
		{
			name:  "reserved reference target",
			field: "envFrom: {MISE_URL: env:SOURCE}",
			want:  "reserved",
		},
		{
			name:  "overlap",
			field: "env: {NPM_TOKEN: literal}\n      envFrom: {NPM_TOKEN: secret:acme-npm}",
			want:  "both env and envFrom",
		},
		{
			name:  "empty reference list",
			field: "envFrom: {NPM_TOKEN: []}",
			want:  "nonempty list",
		},
		{
			name:  "unknown provider",
			field: "envFrom: {NPM_TOKEN: command:vault}",
			want:  "env:SOURCE reference",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: stdio\n    command: server\n    install:\n      tools: [{tool: fixture, version: latest}]\n      "+test.field+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "mcp.server: install") {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSecretReferencesPreserveNamesWithoutResolving(t *testing.T) {
	root := t.TempDir()
	write(t, root, manifest.DefaultPath, `version: '0.1'
mcp:
  server:
    transport: stdio
    command: server
    envFrom:
      TOKEN: ['secret:team/token with spaces=日本語', 'env:SOURCE:with spaces', 'secret:secret:literal']
      OTHER: 'env:SOURCE'
`)
	loaded, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
	if err != nil {
		t.Fatal(err)
	}

	setup, err := loaded.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}

	if len(setup.MCP["server"].EnvironmentFrom["TOKEN"]) != 3 || setup.MCP["server"].EnvironmentFrom["TOKEN"][1] != "env:SOURCE:with spaces" || setup.MCP["server"].EnvironmentFrom["TOKEN"][2] != "secret:secret:literal" || setup.MCP["server"].EnvironmentFrom["TOKEN"][0] != "secret:team/token with spaces=日本語" || setup.MCP["server"].EnvironmentFrom["OTHER"][0] != "env:SOURCE" {
		t.Fatal("credential reference was changed")
	}
}

func TestEnvironmentSourceListsAcceptYAMLAliases(t *testing.T) {
	root := t.TempDir()
	write(t, root, manifest.DefaultPath, `version: '0.1'
mcp:
  server:
    transport: stdio
    command: server
    envFrom:
      TOKEN: &source 'env:SOURCE'
      OTHER: [*source, 'secret:backup']
`)
	document := load(t, root, manifest.DefaultPath)
	setup, err := document.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}
	sources := setup.MCP["server"].EnvironmentFrom
	if sources["TOKEN"][0] != "env:SOURCE" || len(sources["OTHER"]) != 2 || sources["OTHER"][0] != "env:SOURCE" || sources["OTHER"][1] != "secret:backup" {
		t.Fatalf("YAML alias changed references: %#v", sources)
	}
}
