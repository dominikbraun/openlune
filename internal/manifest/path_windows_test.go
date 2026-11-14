package manifest_test

import (
	"testing"

	"github.com/dominikbraun/openlune/internal/manifest"
)

func TestWindowsRelativeManifestPaths(t *testing.T) {
	actual, err := manifest.NormalizePath(`.\openlune\manifest.yaml`)
	if err != nil || actual != "openlune/manifest.yaml" {
		t.Fatalf("native relative path: %q, %v", actual, err)
	}

	for _, name := range []string{`C:\outside.yaml`, `C:outside.yaml`, `\outside.yaml`, `\\server\share\outside.yaml`, `..\outside.yaml`} {
		if _, err := manifest.NormalizePath(name); err == nil {
			t.Errorf("accepted path outside the manifest boundary: %q", name)
		}
	}
}
