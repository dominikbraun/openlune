// Package mise owns OpenLune's pinned, private mise executable. Acquisition is
// explicit; this package neither executes mise nor participates in planning.
package mise

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
)

// TestedMiseVersion identifies the upstream release checked for acquisition and
// the bounded provisioning pre-check. It is independent of client/adapter versions.
const TestedMiseVersion = "2026.11.6"

const (
	darwinARM64DownloadURL = "https://github.com/jdx/mise/releases/download/v" + TestedMiseVersion + "/mise-v" + TestedMiseVersion + "-macos-arm64"
	darwinARM64SHA256      = "8b9b3459f331bde1e7b830d829dddd7cda5a558063103e451fba9f976e91acdb"
	darwinARM64Size        = 142276064
)

type release struct {
	version  string
	platform string
	url      string
	sha256   string
	size     int64
}

// pinnedRelease contains only platforms checked for this implementation. Digests
// and sizes come from the official release, not from the download response.
func pinnedRelease(goos, goarch string) (release, error) {
	if goos != "darwin" || goarch != "arm64" {
		return release{}, fmt.Errorf("managed mise %s is unsupported on %s/%s; no tested release is pinned for this platform", TestedMiseVersion, goos, goarch)
	}

	return release{
		version:  TestedMiseVersion,
		platform: "darwin-arm64",
		url:      darwinARM64DownloadURL,
		sha256:   darwinARM64SHA256,
		size:     darwinARM64Size,
	}, nil
}

// Downloader is constructed with NewDownloader. The caller owns the HTTP client and
// supplies an absolute private OpenLune storage directory, separate from personal
// mise storage. Its ancestors are trusted; symlinks at or below it are rejected.
// Use one acquisition at a time per storage directory. There is no cross-process
// coordination or power-loss durability guarantee.
type Downloader struct {
	storageDirectory string
	client           *http.Client
	release          release
}

// NewDownloader performs no filesystem or network operations. The HTTP client must
// supply a finite timeout; request cancellation is also propagated to downloads.
func NewDownloader(storageDirectory string, client *http.Client) (*Downloader, error) {
	if !filepath.IsAbs(storageDirectory) {
		return nil, fmt.Errorf("managed mise requires an absolute private storage directory")
	}

	if client == nil || client.Timeout <= 0 {
		return nil, fmt.Errorf("managed mise requires an HTTP client with a finite positive timeout")
	}

	pinned, err := pinnedRelease(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}

	return &Downloader{
		storageDirectory: filepath.Clean(storageDirectory),
		client:           client,
		release:          pinned,
	}, nil
}

func (d *Downloader) directory() string {
	return path.Join("mise", d.release.version, d.release.platform)
}

func (d *Downloader) executablePath() string {
	return filepath.Join(d.storageDirectory, filepath.FromSlash(d.directory()), "mise")
}

// Lookup verifies the stored executable without writing or downloading anything.
// A missing executable returns an error matching os.ErrNotExist. Invalid stored
// files fail explicitly; neither Lookup nor Ensure executes or trusts them.
func (d *Downloader) Lookup(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	root, err := d.openStorage(false)
	if err != nil {
		return "", err
	}
	defer root.Close()

	if err := d.verifyStored(ctx, root); err != nil {
		return "", err
	}

	return d.executablePath(), nil
}

// Ensure returns a verified stored executable, downloading it if missing.
// Existing executables are rehashed before reuse. Downloads are staged beside
// the destination to keep partial or unverified bytes unpublished and allow
// atomic publication with a hard link on the same filesystem.
// Invalid existing files require manual removal before retrying. Ensure neither
// installs packages nor runs mise.
func (d *Downloader) Ensure(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	root, err := d.openStorage(true)
	if err != nil {
		return "", err
	}
	defer root.Close()

	err = d.verifyStored(ctx, root)
	if err == nil {
		return d.executablePath(), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.release.url, nil)
	if err != nil {
		return "", fmt.Errorf("create mise %s download request: %w", d.release.version, err)
	}
	request.Header.Set("User-Agent", "OpenLune")

	response, err := d.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("download mise %s from %s: %w", d.release.version, d.release.url, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download mise %s from %s: HTTP %d", d.release.version, d.release.url, response.StatusCode)
	}

	temporaryPath := path.Join(d.directory(), ".download-"+rand.Text())
	file, err := root.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("stage mise at %s: %w", d.executablePath(), err)
	}
	defer root.Remove(temporaryPath)
	defer file.Close()

	if err := d.verifyContent(io.TeeReader(response.Body, file)); err != nil {
		return "", fmt.Errorf("download mise %s from %s: %w", d.release.version, d.release.url, err)
	}

	if err := file.Chmod(0700); err != nil {
		return "", fmt.Errorf("make mise executable at %s: %w", d.executablePath(), err)
	}

	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close staged mise at %s: %w", d.executablePath(), err)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// Link publishes a complete file without overwriting a destination created
	// during the download. The deferred removal unlinks only the staging name.
	if err := root.Link(temporaryPath, path.Join(d.directory(), "mise")); err != nil {
		return "", fmt.Errorf("publish mise at %s: %w", d.executablePath(), err)
	}

	return d.executablePath(), nil
}

func (d *Downloader) openStorage(create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(d.storageDirectory, 0700); err != nil {
			return nil, fmt.Errorf("create mise storage %s: %w", d.storageDirectory, err)
		}
	}

	info, err := os.Lstat(d.storageDirectory)
	if err != nil {
		return nil, fmt.Errorf("inspect mise storage %s: %w", d.storageDirectory, err)
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("mise storage %s must be a directory, not a symlink", d.storageDirectory)
	}

	root, err := os.OpenRoot(d.storageDirectory)
	if err != nil {
		return nil, fmt.Errorf("open mise storage %s: %w", d.storageDirectory, err)
	}

	for _, name := range []string{"mise", path.Join("mise", d.release.version), d.directory()} {
		if create {
			err = root.Mkdir(name, 0700)
			if err != nil && !errors.Is(err, os.ErrExist) {
				root.Close()

				return nil, fmt.Errorf("create mise directory %s: %w", name, err)
			}
		}

		info, err := root.Lstat(name)
		if err != nil {
			root.Close()

			return nil, fmt.Errorf("inspect mise directory %s: %w", name, err)
		}

		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			root.Close()

			return nil, fmt.Errorf("mise directory %s must be a directory, not a symlink", name)
		}
	}

	return root, nil
}

func (d *Downloader) verifyStored(ctx context.Context, root *os.Root) error {
	name := path.Join(d.directory(), "mise")
	info, err := root.Lstat(name)
	if err != nil {
		return fmt.Errorf("inspect managed mise %s: %w", d.executablePath(), err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("managed mise %s must be a regular file, not a symlink", d.executablePath())
	}

	if info.Mode().Perm()&0100 == 0 || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("managed mise %s must be owner-executable and not group/world-writable; remove the invalid file and retry acquisition", d.executablePath())
	}

	file, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open managed mise %s: %w", d.executablePath(), err)
	}
	defer file.Close()

	if err := d.verifyContent(file); err != nil {
		return fmt.Errorf("invalid managed mise %s: %w; remove the invalid file and retry acquisition", d.executablePath(), err)
	}

	return ctx.Err()
}

func (d *Downloader) verifyContent(reader io.Reader) error {
	hash := sha256.New()
	written, err := io.Copy(hash, io.LimitReader(reader, d.release.size+1))
	if err != nil {
		return fmt.Errorf("read executable: %w", err)
	}

	if written != d.release.size {
		return fmt.Errorf("executable size mismatch: expected %d bytes, received %d (read limited to expected size plus one)", d.release.size, written)
	}

	actual := fmt.Sprintf("%x", hash.Sum(nil))
	if actual != d.release.sha256 {
		return fmt.Errorf("SHA-256 mismatch: expected %s, received %s", d.release.sha256, actual)
	}

	return nil
}
