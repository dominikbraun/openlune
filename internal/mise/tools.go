package mise

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"
)

const Platform = "darwin/arm64"

// ToolRequirement declares a mise tool and version request. Mise interprets both,
// chooses the backend and resolves dependencies. OpenLune does not distinguish
// runtimes from packages or guess which other tools they need.
type ToolRequirement struct {
	Tool           string `json:"tool"`
	VersionRequest string `json:"version"`
}

// CheckPlatform rejects hosts whose managed integration is not implemented.
func CheckPlatform() error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return fmt.Errorf("managed provisioning is implemented only on darwin/arm64, not %s/%s", runtime.GOOS, runtime.GOARCH)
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
