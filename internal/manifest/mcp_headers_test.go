package manifest_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestHTTPHeadersSeparateLiteralsFromEnvironmentReferences(t *testing.T) {
	root := t.TempDir()
	write(t, root, manifest.DefaultPath, `version: '0.1'
mcp:
  server:
    transport: http
    url: https://example.com/mcp
    headers:
      X-Workspace: acme
      X-Price: "$5 {literal} 100$"
    headersFrom:
      Authorization: "Bearer ${env:TRACKER_TOKEN}"
      X-Api-Key: "${env:TRACKER_KEY}"
      X-Route: "$${env:REGION}/${env:TENANT}-${env:REGION}"
`)

	setup, err := load(t, root, "").Resolve(client.GrokBuild)
	if err != nil {
		t.Fatal(err)
	}

	server := setup.MCP["server"]
	wantHeaders := map[string]string{
		"X-Workspace": "acme",
		"X-Price":     "$5 {literal} 100$",
	}
	wantTemplates := map[string]spec.HeaderTemplate{
		"Authorization": {
			{Literal: "Bearer "},
			{Variable: "TRACKER_TOKEN"},
		},
		"X-Api-Key": {{Variable: "TRACKER_KEY"}},
		"X-Route": {
			{Literal: "$"},
			{Variable: "REGION"},
			{Literal: "/"},
			{Variable: "TENANT"},
			{Literal: "-"},
			{Variable: "REGION"},
		},
	}

	if !reflect.DeepEqual(server.Headers, wantHeaders) || !reflect.DeepEqual(server.HeadersFrom, wantTemplates) {
		t.Fatalf("header declarations changed: %#v %#v", server.Headers, server.HeadersFrom)
	}

	if variables := server.HeadersFrom["X-Route"].Variables(); !reflect.DeepEqual(variables, []string{"REGION", "TENANT"}) {
		t.Fatalf("referenced variables = %#v", variables)
	}
}

func TestInvalidHTTPHeaders(t *testing.T) {
	for _, test := range []struct {
		name   string
		fields string
		want   string
	}{
		{
			name:   "reference in a literal header",
			fields: "headers: {Authorization: 'Bearer ${env:TOKEN}'}",
			want:   "headers.Authorization: literal values cannot contain ${",
		},
		{
			name:   "native placeholder in a literal header",
			fields: "headers: {X-Home: '${userHome}'}",
			want:   "headers.X-Home: literal values cannot contain ${",
		},
		{
			name:   "bare variable form in a literal header",
			fields: "headers: {X-Home: 'in $HOME'}",
			want:   "headers.X-Home: literal values cannot contain ${ or $NAME",
		},
		{
			name:   "bare variable form beside a reference",
			fields: "headersFrom: {X-Path: '$HOME/${env:TOKEN}'}",
			want:   "headersFrom.X-Path: literal text cannot contain $NAME",
		},
		{
			name:   "template without a reference",
			fields: "headersFrom: {Authorization: Bearer literal}",
			want:   "headersFrom.Authorization: requires at least one ${env:NAME} reference",
		},
		{
			name:   "empty template",
			fields: "headersFrom: {Authorization: ''}",
			want:   "headersFrom.Authorization: requires at least one ${env:NAME} reference",
		},
		{
			name:   "client syntax instead of a reference",
			fields: "headersFrom: {Authorization: 'Bearer ${TOKEN}'}",
			want:   "headersFrom.Authorization: references must be written as ${env:NAME}",
		},
		{
			name:   "other placeholder beside a reference",
			fields: "headersFrom: {X-Path: '${env:TOKEN}-${workspaceFolder}'}",
			want:   "headersFrom.X-Path: references must be written as ${env:NAME}",
		},
		{
			name:   "default syntax",
			fields: "headersFrom: {Authorization: '${env:TOKEN:-fallback}'}",
			want:   "headersFrom.Authorization: references must be written as ${env:NAME}",
		},
		{
			name:   "secret reference",
			fields: "headersFrom: {Authorization: '${secret:TOKEN}'}",
			want:   "headersFrom.Authorization: references must be written as ${env:NAME}",
		},
		{
			name:   "unnamed reference",
			fields: "headersFrom: {Authorization: '${env:}'}",
			want:   "headersFrom.Authorization: references must be written as ${env:NAME}",
		},
		{
			name:   "whitespace around the variable name",
			fields: "headersFrom: {X-Api-Key: '${env: TRACKER_KEY }'}",
			want:   "headersFrom.X-Api-Key: references must be written as ${env:NAME}",
		},
		{
			name:   "unclosed reference",
			fields: "headersFrom: {Authorization: 'Bearer ${env:TOKEN'}",
			want:   "headersFrom.Authorization: references must be written as ${env:NAME}",
		},
		{
			name:   "header in both maps with different case",
			fields: "headers: {authorization: fixed}\n    headersFrom: {Authorization: '${env:TOKEN}'}",
			want:   "headersFrom.Authorization: header is also declared as headers.authorization",
		},
		{
			name:   "header twice with different case",
			fields: "headers: {X-Team: one, x-team: two}",
			want:   "headers.x-team: header is also declared as headers.X-Team",
		},
		{
			name:   "blank header name",
			fields: "headers: {' ': value}",
			want:   "headers must contain nonblank names",
		},
		{
			name:   "list of references",
			fields: "headersFrom: {Authorization: [env:TOKEN]}",
			want:   "decode YAML",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: http\n    url: https://example.com/mcp\n    "+test.fields+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), manifest.DefaultPath) {
				t.Fatalf("error = %v, want %q with manifest path", err, test.want)
			}
		})
	}
}

func TestHeadersApplyOnlyToHTTPServers(t *testing.T) {
	for _, field := range []string{"headers: {X-Workspace: acme}", "headers: {}", "headersFrom: {Authorization: '${env:TOKEN}'}", "headersFrom: {}"} {
		t.Run(field, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: stdio\n    command: server\n    "+field+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), "mcp.server") || !strings.Contains(err.Error(), "headers and headersFrom apply only to HTTP servers") {
				t.Fatalf("stdio header error = %v", err)
			}
		})
	}
}
