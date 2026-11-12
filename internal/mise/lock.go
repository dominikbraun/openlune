package mise

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"fmt"
	"github.com/dominikbraun/openlune/internal/state"
	"runtime"
	"strings"
	"unicode/utf8"
)

const lockPlatform = "macos-arm64"

// ToolRequirement declares a mise tool and version request. Mise interprets both,
// chooses the backend and resolves dependencies. OpenLune does not distinguish
// runtimes from packages or guess which other tools they need.
type ToolRequirement struct {
	Tool           string `json:"tool"`
	VersionRequest string `json:"version"`
}

// LockFile keeps a mise lock file's bytes and original relative path.
// SHA256 detects edits. It does not prove where the file came from or whether
// mise locked every dependency.
type LockFile struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	SHA256  string `json:"sha256"`
}

// Lock preserves mise's version, platform and native lock files. OpenLune checks
// paths and hashes; mise interprets dependency and version data. Hashes detect
// edits, not package origin or complete dependency coverage.
type Lock struct {
	MiseVersion string     `json:"miseVersion"`
	Platform    string     `json:"platform"`
	NativeFiles []LockFile `json:"nativeFiles"`
}

// CheckPlatform rejects hosts without a qualified managed mise integration.
func CheckPlatform() error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return fmt.Errorf("locked provisioning is qualified only on darwin/arm64, not %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	return nil
}

// ValidateTools checks basic structure without interpreting mise selectors or
// version syntax. It leaves the input unchanged.
func ValidateTools(tools []ToolRequirement) error {
	if len(tools) == 0 {
		return fmt.Errorf("at least one managed tool requirement is required")
	}

	seen := make(map[string]bool)

	for _, requirement := range tools {
		if !literalValue(requirement.Tool) || strings.TrimSpace(requirement.Tool) == "" || !literalValue(requirement.VersionRequest) || strings.TrimSpace(requirement.VersionRequest) == "" {
			return fmt.Errorf("tool identifiers and version requests must be nonblank UTF-8 without NUL")
		}

		if seen[requirement.Tool] {
			return fmt.Errorf("duplicate tool requirement %q", requirement.Tool)
		}

		seen[requirement.Tool] = true
	}

	return nil
}

func literalValue(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00')
}

func digest(content []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(content))
}

// Validate checks the supported mise version and platform, native paths and hashes.
// It reads no files and does not interpret native lock content.
func (lock Lock) Validate() error {
	if lock.MiseVersion != TestedMiseVersion || lock.Platform != lockPlatform {
		return fmt.Errorf("unsupported mise version or platform; resolve the installation again")
	}

	previous := ""
	hasMiseLock := false

	for _, file := range lock.NativeFiles {
		if !safeRelative(file.Path) || (file.Path != "mise.lock" && !strings.HasPrefix(file.Path, ".mise/locks/")) || file.Path <= previous || digest(file.Content) != file.SHA256 {
			return fmt.Errorf("invalid, duplicate, unordered or edited native lock file %q", file.Path)
		}

		hasMiseLock = hasMiseLock || file.Path == "mise.lock" && len(file.Content) != 0
		previous = file.Path
	}

	if !hasMiseLock {
		return fmt.Errorf("lock requires a nonempty native mise.lock")
	}

	return nil
}

func readLock(directory string) (Lock, error) {
	lock := Lock{
		MiseVersion: TestedMiseVersion,
		Platform:    lockPlatform,
	}

	managedDirectory := filepath.Join(directory, "managed")
	root, err := os.OpenRoot(managedDirectory)
	if err != nil {
		return Lock{}, err
	}
	defer root.Close()

	var nativeLockPaths []string

	err = fs.WalkDir(root.FS(), ".mise/locks", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if name == ".mise/locks" && errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}

			return walkErr
		}

		if entry.IsDir() {
			return nil
		}

		if !entry.Type().IsRegular() {
			return fmt.Errorf("native lock sidecar %s must be a regular file", name)
		}

		nativeLockPaths = append(nativeLockPaths, name)

		return nil
	})
	if err != nil {
		return Lock{}, fmt.Errorf("discover native mise sidecars: %w", err)
	}

	nativeLockPaths = append(nativeLockPaths, "mise.lock")
	workspace, err := state.OpenWorkspace(managedDirectory)
	if err != nil {
		return Lock{}, err
	}
	defer workspace.Close()

	for _, name := range nativeLockPaths {
		observed, err := workspace.Read(name)
		if err != nil {
			return Lock{}, err
		}

		lock.NativeFiles = append(lock.NativeFiles, LockFile{
			Path:    name,
			Content: observed.Content,
			SHA256:  digest(observed.Content),
		})
	}

	if err := lock.Validate(); err != nil {
		return Lock{}, fmt.Errorf("resolved lock: %w", err)
	}

	return lock, nil
}

func checkNativeLocks(directory string, lock Lock) error {
	observed, err := readLock(directory)
	if err != nil {
		return fmt.Errorf("check native locks: %w", err)
	}

	if len(observed.NativeFiles) != len(lock.NativeFiles) {
		return fmt.Errorf("native lock file set differs from the locked files")
	}

	for index, file := range lock.NativeFiles {
		if observed.NativeFiles[index].Path != file.Path {
			return fmt.Errorf("native lock file set differs from the locked files")
		}

		if !bytes.Equal(observed.NativeFiles[index].Content, file.Content) {
			return fmt.Errorf("native lock %s differs from the locked bytes", file.Path)
		}
	}

	return nil
}
