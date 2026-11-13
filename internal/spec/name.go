package spec

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// ValidateNativeName checks name text without applying client-specific rules.
// It preserves accepted names. Adapters enforce documented client constraints.
func ValidateNativeName(name string) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("native name must contain nonblank UTF-8 text without NUL")
	}

	return nil
}
