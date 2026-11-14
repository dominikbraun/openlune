package mise

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testExecutable = "verified mise fixture\n"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func testDownloader(t *testing.T, transport roundTripFunc) *Downloader {
	t.Helper()

	return &Downloader{
		storageDirectory: filepath.Join(t.TempDir(), "private"),
		client: &http.Client{
			Transport: transport,
			Timeout:   time.Second,
		},
		release: release{
			version:  "test-version",
			platform: "test-platform",
			url:      "https://example.invalid/mise",
			sha256:   fmt.Sprintf("%x", sha256.Sum256([]byte(testExecutable))),
			size:     int64(len(testExecutable)),
		},
	}
}

func response(content string, status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(content)),
		Header:     make(http.Header),
	}
}

func TestAcquisitionAndVerifiedOfflineReuse(t *testing.T) {
	requests := 0
	downloader := testDownloader(t, func(request *http.Request) (*http.Response, error) {
		requests++

		if request.URL.String() != "https://example.invalid/mise" || request.Method != http.MethodGet {
			t.Fatalf("unexpected download: %s %s", request.Method, request.URL)
		}

		return response(testExecutable, http.StatusOK), nil
	})

	if _, err := downloader.Lookup(context.Background()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing executable: %v", err)
	}

	if _, err := os.Stat(downloader.storageDirectory); !errors.Is(err, os.ErrNotExist) || requests != 0 {
		t.Fatalf("Lookup created storage or downloaded: %v, requests=%d", err, requests)
	}

	executable, err := downloader.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if executable != downloader.executablePath() || !filepath.IsAbs(executable) || requests != 1 {
		t.Fatalf("acquisition: %q, requests=%d", executable, requests)
	}

	content, err := os.ReadFile(executable)
	if err != nil || string(content) != testExecutable {
		t.Fatalf("published content: %q, %v", content, err)
	}

	before, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && before.Mode().Perm() != 0700 {
		t.Fatalf("executable permissions: %v", before.Mode())
	}

	for _, name := range []string{downloader.storageDirectory, "mise", "mise/test-version", "mise/test-version/test-platform"} {
		if !filepath.IsAbs(name) {
			name = filepath.Join(downloader.storageDirectory, name)
		}

		info, err := os.Stat(name)
		if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0700) {
			t.Fatalf("private directory %s: %v, %v", name, info, err)
		}
	}

	downloader.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("verified reuse attempted a download")

		return nil, errors.New("offline")
	})

	for _, operation := range []func(context.Context) (string, error){downloader.Lookup, downloader.Ensure} {
		found, err := operation(context.Background())
		if err != nil || found != executable {
			t.Fatalf("verified reuse: %q, %v", found, err)
		}
	}

	after, err := os.Stat(executable)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("reuse rewrote executable: %v", err)
	}

	assertNoStagingFiles(t, downloader)
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestDownloadFailuresLeaveNoExecutableAndCanRetry(t *testing.T) {
	cases := []struct {
		name      string
		transport roundTripFunc
		message   string
	}{
		{
			name: "HTTP failure",
			transport: func(*http.Request) (*http.Response, error) {
				return response("not found", http.StatusNotFound), nil
			},
			message: "HTTP 404",
		},
		{
			name: "network failure",
			transport: func(*http.Request) (*http.Response, error) {
				return nil, errors.New("network unavailable")
			},
			message: "network unavailable",
		},
		{
			name: "corrupt bytes",
			transport: func(*http.Request) (*http.Response, error) {
				return response(strings.Repeat("x", len(testExecutable)), http.StatusOK), nil
			},
			message: "SHA-256 mismatch",
		},
		{
			name: "truncated body",
			transport: func(*http.Request) (*http.Response, error) {
				return response("short", http.StatusOK), nil
			},
			message: "size mismatch",
		},
		{
			name: "oversized body",
			transport: func(*http.Request) (*http.Response, error) {
				return response(testExecutable+"extra", http.StatusOK), nil
			},
			message: "size mismatch",
		},
		{
			name: "interrupted body",
			transport: func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(io.MultiReader(strings.NewReader("part"), failedReader{})),
				}, nil
			},
			message: "unexpected EOF",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			downloader := testDownloader(t, testCase.transport)
			executable, err := downloader.Ensure(context.Background())
			if err == nil || executable != "" || !strings.Contains(err.Error(), testCase.message) {
				t.Fatalf("failed acquisition: %q, %v", executable, err)
			}

			if _, err := os.Lstat(downloader.executablePath()); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failure published executable: %v", err)
			}

			assertNoStagingFiles(t, downloader)

			downloader.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(testExecutable, http.StatusOK), nil
			})

			if _, err := downloader.Ensure(context.Background()); err != nil {
				t.Fatalf("retry after failed download: %v", err)
			}
		})
	}
}

func TestStoredExecutableMustStillBeValid(t *testing.T) {
	for _, change := range []string{"content", "not executable", "writable by others", "symlink", "directory"} {
		t.Run(change, func(t *testing.T) {
			if runtime.GOOS == "windows" && (change == "not executable" || change == "writable by others") {
				t.Skip("Windows does not expose POSIX permission bits")
			}
			downloader := testDownloader(t, func(*http.Request) (*http.Response, error) {
				return response(testExecutable, http.StatusOK), nil
			})
			executable, err := downloader.Ensure(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			switch change {
			case "content":
				err = os.WriteFile(executable, []byte(strings.Repeat("x", len(testExecutable))), 0700)
			case "not executable":
				err = os.Chmod(executable, 0600)
			case "writable by others":
				err = os.Chmod(executable, 0720)
			case "symlink", "directory":
				if err := os.Remove(executable); err != nil {
					t.Fatal(err)
				}

				if change == "symlink" {
					target := filepath.Join(t.TempDir(), "unrelated")
					if err := os.WriteFile(target, []byte(testExecutable), 0700); err != nil {
						t.Fatal(err)
					}

					err = os.Symlink(target, executable)
					if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314)) {
						t.Skip("symlink creation requires Windows Developer Mode or privilege")
					}
				} else {
					err = os.Mkdir(executable, 0700)
				}
			}
			if err != nil {
				t.Fatal(err)
			}

			downloader.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid existing executable triggered silent replacement")

				return nil, errors.New("offline")
			})

			for _, operation := range []func(context.Context) (string, error){downloader.Lookup, downloader.Ensure} {
				if executable, err := operation(context.Background()); err == nil || executable != "" {
					t.Fatalf("invalid executable accepted: %q, %v", executable, err)
				}
			}
		})
	}
}

func TestUnsafeStoragePathsFailBeforeDownloading(t *testing.T) {
	for _, component := range []string{".", "mise", "mise/test-version", "mise/test-version/test-platform"} {
		t.Run(component, func(t *testing.T) {
			downloader := testDownloader(t, func(*http.Request) (*http.Response, error) {
				t.Fatal("unsafe storage triggered a download")

				return nil, errors.New("unexpected download")
			})
			link := filepath.Join(downloader.storageDirectory, component)
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}

			target := t.TempDir()
			if err := os.Symlink(target, link); err != nil {
				if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314)) {
					t.Skip("symlink creation requires Windows Developer Mode or privilege")
				}
				t.Fatal(err)
			}

			if _, err := downloader.Ensure(context.Background()); err == nil {
				t.Fatal("storage symlink accepted")
			}

			entries, err := os.ReadDir(target)
			if err != nil || len(entries) != 0 {
				t.Fatalf("symlink target modified: %v, %v", entries, err)
			}
		})
	}
}

func TestCancellationBeforeAndDuringDownload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	downloader := testDownloader(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("cancelled operation downloaded")

		return nil, errors.New("unexpected download")
	})

	for _, operation := range []func(context.Context) (string, error){downloader.Lookup, downloader.Ensure} {
		if _, err := operation(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("pre-cancelled operation: %v", err)
		}
	}

	if _, err := os.Stat(downloader.storageDirectory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-cancelled operation wrote storage: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()

	downloader.client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		cancel()

		return nil, request.Context().Err()
	})

	if _, err := downloader.Ensure(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("download cancellation: %v", err)
	}

	assertNoStagingFiles(t, downloader)
}

type cancellingReader struct {
	reader io.Reader
	cancel context.CancelFunc
}

func (r cancellingReader) Read(buffer []byte) (int, error) {
	count, err := r.reader.Read(buffer)
	r.cancel()

	return count, err
}

func TestCancellationBeforePublicationDiscardsStagedExecutable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	downloader := testDownloader(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(cancellingReader{
				reader: strings.NewReader(testExecutable),
				cancel: cancel,
			}),
		}, nil
	})

	if _, err := downloader.Ensure(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation after staging: %v", err)
	}

	if _, err := os.Lstat(downloader.executablePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled download published executable: %v", err)
	}

	assertNoStagingFiles(t, downloader)
}

func TestPublicationDoesNotOverwriteNewDestination(t *testing.T) {
	var downloader *Downloader
	downloader = testDownloader(t, func(*http.Request) (*http.Response, error) {
		if err := os.WriteFile(downloader.executablePath(), []byte("another writer"), 0600); err != nil {
			t.Fatal(err)
		}

		return response(testExecutable, http.StatusOK), nil
	})

	if _, err := downloader.Ensure(context.Background()); !errors.Is(err, os.ErrExist) {
		t.Fatalf("destination collision: %v", err)
	}

	content, err := os.ReadFile(downloader.executablePath())
	if err != nil || string(content) != "another writer" {
		t.Fatalf("concurrent destination replaced: %q, %v", content, err)
	}

	assertNoStagingFiles(t, downloader)
}

func TestConstructorAndPlatformBoundary(t *testing.T) {
	storage := filepath.Join(t.TempDir(), "absent")
	client := &http.Client{Timeout: time.Minute}

	if _, err := NewDownloader("relative", client); err == nil {
		t.Fatal("relative storage accepted")
	}

	for _, invalidClient := range []*http.Client{nil, {}, {Timeout: -time.Second}} {
		if _, err := NewDownloader(storage, invalidClient); err == nil {
			t.Fatal("missing download timeout accepted")
		}
	}

	_, err := NewDownloader(storage, client)
	supported := (runtime.GOOS == "darwin" && runtime.GOARCH == "arm64") || (runtime.GOOS == "linux" && runtime.GOARCH == "amd64") || (runtime.GOOS == "windows" && runtime.GOARCH == "amd64")
	if supported && err != nil || !supported && err == nil {
		t.Fatalf("constructor platform support on %s/%s: %v", runtime.GOOS, runtime.GOARCH, err)
	}

	if _, err := os.Stat(storage); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("constructor created storage: %v", err)
	}

	for _, platform := range [][2]string{{"linux", "arm64"}, {"darwin", "amd64"}, {"windows", "arm64"}} {
		if _, err := pinnedRelease(platform[0], platform[1]); err == nil {
			t.Fatalf("unpinned platform accepted: %v", platform)
		}
	}
}

func assertNoStagingFiles(t *testing.T, downloader *Downloader) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(downloader.storageDirectory, filepath.FromSlash(downloader.directory()), ".download-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("staging files left behind: %v, %v", matches, err)
	}
}

func TestPinnedHostReleases(t *testing.T) {
	for _, host := range []struct {
		os       string
		arch     string
		platform string
		asset    string
		digest   string
		size     int64
	}{
		{
			os:       "darwin",
			arch:     "arm64",
			platform: "darwin-arm64",
			asset:    "macos-arm64",
			digest:   "8b9b3459f331bde1e7b830d829dddd7cda5a558063103e451fba9f976e91acdb",
			size:     142276064,
		},
		{
			os:       "windows",
			arch:     "amd64",
			platform: "windows-amd64",
			asset:    "windows-x64.exe",
			digest:   "7c47026a1eba747411ea23cab9ee60223b2dff190e000ff300d4b3c851fe211f",
			size:     253959288,
		},
		{
			os:       "linux",
			arch:     "amd64",
			platform: "linux-amd64",
			asset:    "linux-x64-musl",
			digest:   "fa7d5e5cad227c0e76f893172eb873964c464785e0fcfbab818cdf058823457d",
			size:     160816408,
		},
	} {
		t.Run(host.platform, func(t *testing.T) {
			pinned, err := pinnedRelease(host.os, host.arch)
			if err != nil {
				t.Fatal(err)
			}

			if pinned.platform != host.platform || pinned.sha256 != host.digest || pinned.size != host.size || pinned.url != "https://github.com/jdx/mise/releases/download/v"+TestedMiseVersion+"/mise-v"+TestedMiseVersion+"-"+host.asset {
				t.Fatalf("wrong host release: %+v", pinned)
			}
		})
	}
}

func TestWindowsExecutablePublicationAndOfflineReuse(t *testing.T) {
	downloader := testDownloader(t, func(*http.Request) (*http.Response, error) {
		return response(testExecutable, http.StatusOK), nil
	})
	downloader.release.platform = "windows-amd64"

	executable, err := downloader.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(executable) != "mise.exe" {
		t.Fatalf("Windows executable path: %s", executable)
	}
	downloader.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("verified Windows executable attempted a download")
		return nil, errors.New("offline")
	})
	for _, operation := range []func(context.Context) (string, error){downloader.Lookup, downloader.Ensure} {
		found, err := operation(context.Background())
		if err != nil || found != executable {
			t.Fatalf("Windows offline reuse: %q, %v", found, err)
		}
	}
	assertNoStagingFiles(t, downloader)
}
