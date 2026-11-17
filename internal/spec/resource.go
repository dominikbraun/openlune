package spec

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidResourceID is the manifest loader's rule for named ownership keys.
// Path consumers reuse it so recorded IDs obey the same portable constraints.
func ValidResourceID(value string) bool {
	if value == "" || !utf8.ValidString(value) || value != strings.ToLower(value) ||
		value == "." || value == ".." || strings.ContainsAny(value, "/\\<>:\"|?*") ||
		strings.HasSuffix(value, ".") || strings.HasSuffix(value, " ") ||
		strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}

	base, _, _ := strings.Cut(value, ".")
	switch base {
	case "con", "prn", "aux", "nul", "conin$", "conout$":
		return false
	}
	if strings.HasPrefix(base, "com") || strings.HasPrefix(base, "lpt") {
		suffix := base[3:]
		if utf8.RuneCountInString(suffix) == 1 && strings.Contains("123456789¹²³", suffix) {
			return false
		}
	}

	return true
}
