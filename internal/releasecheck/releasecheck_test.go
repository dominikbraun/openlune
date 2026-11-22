package releasecheck_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/releasecheck"
)

type releaseServer struct {
	*httptest.Server
	requests atomic.Int32
	tag      atomic.Value
	status   atomic.Int32
}

func newReleaseServer(t *testing.T, tag string) *releaseServer {
	server := &releaseServer{}
	server.tag.Store(tag)
	server.status.Store(http.StatusOK)
	server.Server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		server.requests.Add(1)

		if request.Header.Get("User-Agent") == "" {
			t.Error("request has no User-Agent; GitHub rejects such requests")
		}

		writer.WriteHeader(int(server.status.Load()))
		_, _ = writer.Write([]byte(`{"tag_name": "` + server.tag.Load().(string) + `", "draft": false}`))
	}))
	t.Cleanup(server.Close)

	return server
}

func checker(t *testing.T, server *releaseServer, version string) releasecheck.Checker {
	return releasecheck.Checker{
		Version:   version,
		StatePath: filepath.Join(t.TempDir(), "openlune", "release-check"),
		URL:       server.URL,
		Client:    server.Client(),
	}
}

func newer(checker releasecheck.Checker) string {
	return checker.Start(context.Background()).Newer(5 * time.Second)
}

func ageRecord(t *testing.T, path string, age time.Duration) {
	stamp := time.Now().Add(-age)

	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

func TestReportsNewerReleaseAndChecksOncePerDay(t *testing.T) {
	server := newReleaseServer(t, "v1.3.0")
	releases := checker(t, server, "v1.2.0")

	if latest := newer(releases); latest != "v1.3.0" {
		t.Fatalf("first check = %q, want v1.3.0", latest)
	}

	// The release seen today keeps being reported without another request.
	server.tag.Store("v1.4.0")

	if latest := newer(releases); latest != "v1.3.0" || server.requests.Load() != 1 {
		t.Fatalf("same-day check = %q after %d requests, want remembered v1.3.0 after 1", latest, server.requests.Load())
	}

	ageRecord(t, releases.StatePath, 25*time.Hour)

	if latest := newer(releases); latest != "v1.4.0" || server.requests.Load() != 2 {
		t.Fatalf("next-day check = %q after %d requests, want v1.4.0 after 2", latest, server.requests.Load())
	}
}

func TestRecordFromTheFutureDoesNotSuppressChecks(t *testing.T) {
	server := newReleaseServer(t, "v1.3.0")
	releases := checker(t, server, "v1.2.0")

	newer(releases)
	ageRecord(t, releases.StatePath, -48*time.Hour)
	newer(releases)

	if server.requests.Load() != 2 {
		t.Fatalf("requests = %d, want a new check after the clock moved back", server.requests.Load())
	}
}

func TestReportsOnlyNewerReleases(t *testing.T) {
	for _, test := range []struct {
		running string
		latest  string
		want    string
	}{
		{
			running: "v1.2.0",
			latest:  "v1.2.0",
		},
		{
			running: "v1.10.0",
			latest:  "v1.9.0",
		},
		{
			running: "v1.9.9",
			latest:  "v1.10.0",
			want:    "v1.10.0",
		},
		{
			running: "v0.9.0",
			latest:  "v1.0.0",
			want:    "v1.0.0",
		},
		{
			running: "v1.2.0",
			latest:  "nightly",
		},
	} {
		t.Run(test.running+" "+test.latest, func(t *testing.T) {
			server := newReleaseServer(t, test.latest)

			if latest := newer(checker(t, server, test.running)); latest != test.want {
				t.Fatalf("newer = %q, want %q", latest, test.want)
			}
		})
	}
}

func TestDevelopmentBuildsDoNotCheck(t *testing.T) {
	for _, version := range []string{
		"dev",
		"v0.0.0-20261122130000-6a1ca0ac1234",
		"v1.2.4-0.20261122130000-6a1ca0ac1234",
		"v1.2.3+dirty",
		"",
	} {
		t.Run(version, func(t *testing.T) {
			server := newReleaseServer(t, "v9.0.0")
			releases := checker(t, server, version)

			if latest := newer(releases); latest != "" || server.requests.Load() != 0 {
				t.Fatalf("newer = %q after %d requests, want no check", latest, server.requests.Load())
			}

			if _, err := os.Stat(releases.StatePath); !os.IsNotExist(err) {
				t.Fatalf("state record exists after a development build: %v", err)
			}
		})
	}
}

// A failed request is silent, keeps the release seen before and still counts
// as the day's check, so being offline or rate-limited does not cause a
// request on every run.
func TestFailedCheckIsSilentAndCountsAsTheDaysCheck(t *testing.T) {
	server := newReleaseServer(t, "v1.3.0")
	releases := checker(t, server, "v1.2.0")

	newer(releases)
	ageRecord(t, releases.StatePath, 25*time.Hour)
	server.status.Store(http.StatusForbidden)

	if latest := newer(releases); latest != "v1.3.0" {
		t.Fatalf("failed check = %q, want remembered v1.3.0", latest)
	}

	if latest := newer(releases); latest != "v1.3.0" || server.requests.Load() != 2 {
		t.Fatalf("after failure = %q after %d requests, want no retry the same day", latest, server.requests.Load())
	}
}

func TestUnreachableEndpointIsSilent(t *testing.T) {
	server := newReleaseServer(t, "v1.3.0")
	releases := checker(t, server, "v1.2.0")
	server.Close()

	if latest := newer(releases); latest != "" {
		t.Fatalf("newer = %q, want silence when offline", latest)
	}
}

func TestSlowCheckIsAbandoned(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "release-check")
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		<-release
		_, _ = writer.Write([]byte(`{"tag_name": "v1.3.0"}`))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	t.Cleanup(cancel)

	releases := releasecheck.Checker{
		Version:   "v1.2.0",
		StatePath: statePath,
		URL:       server.URL,
		Client:    server.Client(),
	}
	started := time.Now()

	if latest := releases.Start(ctx).Newer(50 * time.Millisecond); latest != "" {
		t.Fatalf("newer = %q, want nothing before the response arrives", latest)
	}

	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("waited %v for a slow check", elapsed)
	}
}
