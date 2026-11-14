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

// TestedMiseVersion is the mise release checked for downloading and the initial
// provisioning tests. It is separate from AI-client and adapter versions.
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

// pinnedRelease selects official executable assets. Sizes and digests come from
// the release metadata, not the response being downloaded. The Linux musl asset
// avoids requiring a particular host glibc version for mise itself.
func pinnedRelease(goos, goarch string) (release, error) {
	switch goos + "/" + goarch {
	case "darwin/arm64":
		return release{
			version:  TestedMiseVersion,
			platform: "darwin-arm64",
			url:      darwinARM64DownloadURL,
			sha256:   darwinARM64SHA256,
			size:     darwinARM64Size,
		}, nil
	case "linux/amd64":
		return release{
			version:  TestedMiseVersion,
			platform: "linux-amd64",
			url:      "https://github.com/jdx/mise/releases/download/v" + TestedMiseVersion + "/mise-v" + TestedMiseVersion + "-linux-x64-musl",
			sha256:   "fa7d5e5cad227c0e76f893172eb873964c464785e0fcfbab818cdf058823457d",
			size:     160816408,
		}, nil
	case "windows/amd64":
		return release{
			version:  TestedMiseVersion,
			platform: "windows-amd64",
			url:      "https://github.com/jdx/mise/releases/download/v" + TestedMiseVersion + "/mise-v" + TestedMiseVersion + "-windows-x64.exe",
			sha256:   "7c47026a1eba747411ea23cab9ee60223b2dff190e000ff300d4b3c851fe211f",
			size:     253959288,
		}, nil
	default:
		return release{}, fmt.Errorf("managed mise %s is not implemented on %s/%s; no release is pinned for this platform", TestedMiseVersion, goos, goarch)
	}
}

// Downloader fetches and verifies mise. Create it with NewDownloader and supply
// an HTTP client and an absolute private storage directory. The caller owns the
// client. Storage must be separate from personal mise storage, with trusted parent
// directories. Symlinks at or below the storage directory are rejected.
//
// Run one acquisition at a time per storage directory. Downloader does not
// coordinate processes or guarantee that writes survive a power loss.
type Downloader struct {
	storageDirectory string
	client           *http.Client
	release          release
}

// NewDownloader creates a downloader without reading files or using the network.
// The HTTP client must have a finite timeout. Canceling a request also cancels
// its download.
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

func (d *Downloader) executableName() string {
	if d.release.platform == "windows-amd64" {
		return "mise.exe"
	}

	return "mise"
}

func (d *Downloader) executablePath() string {
	return filepath.Join(d.storageDirectory, filepath.FromSlash(d.directory()), d.executableName())
}

// Lookup verifies the stored executable without writing or downloading anything.
// A missing executable returns an error matching os.ErrNotExist. Invalid files
// cause an error. Neither Lookup nor Ensure runs the executable.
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

// Ensure returns a verified mise executable, downloading it if missing.
// It checks an existing file's hash before reuse. Downloads go into a temporary
// file beside the destination. Once verified, a hard link publishes the complete
// file atomically on the same filesystem.
//
// Invalid existing files must be removed manually before retrying. Ensure does
// not run mise or install packages.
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
	if err := root.Link(temporaryPath, path.Join(d.directory(), d.executableName())); err != nil {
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
	name := path.Join(d.directory(), d.executableName())
	info, err := root.Lstat(name)
	if err != nil {
		return fmt.Errorf("inspect managed mise %s: %w", d.executablePath(), err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("managed mise %s must be a regular file, not a symlink", d.executablePath())
	}

	// Windows reports synthetic POSIX mode bits; executable access and storage
	// permissions are controlled by the filesystem ACL. Content is verified below.
	if runtime.GOOS != "windows" && (info.Mode().Perm()&0100 == 0 || info.Mode().Perm()&0022 != 0) {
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
