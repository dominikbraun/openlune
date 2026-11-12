package mise

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// This opt-in test downloads and executes the pinned official mise release.
// Ordinary tests use fake HTTP transports and never contact the network.
func TestManagedReleaseIntegration(t *testing.T) {
	if os.Getenv("OPENLUNE_MISE_INTEGRATION") != "1" {
		t.Skip("set OPENLUNE_MISE_INTEGRATION=1 to download and execute the pinned release")
	}

	if _, err := pinnedRelease(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skip(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	storage := t.TempDir()
	downloader, err := NewDownloader(storage, &http.Client{Timeout: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	executable, err := downloader.Ensure(ctx)
	if err != nil {
		t.Fatal(err)
	}

	command := exec.CommandContext(ctx, executable, "--no-config", "version")
	command.Dir = t.TempDir()
	command.Env = []string{
		"PATH=/usr/bin:/bin",
		"HOME=" + t.TempDir(),
		"MISE_DATA_DIR=" + filepath.Join(storage, "data"),
		"MISE_CACHE_DIR=" + filepath.Join(storage, "cache"),
		"MISE_STATE_DIR=" + filepath.Join(storage, "state"),
		"MISE_CONFIG_DIR=" + filepath.Join(storage, "config"),
		"MISE_SYSTEM_CONFIG_DIR=" + filepath.Join(storage, "system"),
	}
	output, err := command.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(output), TestedMiseVersion+" ") {
		t.Fatalf("pinned mise version: %q, %v", output, err)
	}

	// Removing network access from this client must not affect verified reuse.
	downloader.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("repeat acquisition attempted a download")

		return nil, context.Canceled
	})

	if reused, err := downloader.Ensure(ctx); err != nil || reused != executable {
		t.Fatalf("reuse: %q, %v", reused, err)
	}

	t.Logf("verified acquisition and reuse: %s", strings.TrimSpace(string(output)))
}
