package manifest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/manifest"
)

func TestWindowsInstallEnvironmentFollowsHostAliases(t *testing.T) {
	for _, field := range []string{
		"env: {Npm_Token: one, NPM_TOKEN: two}",
		"env: {npm_token: literal}\n      envFrom: {NPM_TOKEN: env:SOURCE}",
		"env: {UserProfile: C:\\personal}",
		"envFrom: {Path: env:SOURCE}",
	} {
		root := t.TempDir()
		write(t, root, manifest.DefaultPath, "version: '0.1'\nmcp:\n  server:\n    transport: stdio\n    command: server\n    install:\n      tools: [{tool: fixture, version: latest}]\n      "+field+"\n")
		if _, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root}); err == nil || !strings.Contains(err.Error(), "mcp.server: install") {
			t.Fatalf("%s: error = %v", field, err)
		}
	}
}
