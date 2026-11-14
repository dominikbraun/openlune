// Package processenv assembles direct child environments using host key semantics.
package processenv

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
)

// Key returns the comparison key used by the operating system.
func Key(key string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(key)
	}

	return key
}

// Values combines layers in order. Windows aliases are emitted once; within a
// map, sorted keys make alias handling deterministic. Validate explicit layers
// with ValidateAliases before combining them.
func Values(layers ...map[string]string) map[string]string {
	values := make(map[string]string)

	for _, layer := range layers {
		keys := make([]string, 0, len(layer))

		for key := range layer {
			keys = append(keys, key)
		}

		slices.Sort(keys)

		for _, key := range keys {
			values[Key(key)] = layer[key]
		}
	}

	return values
}

// Merge gives explicit layers precedence over inherited entries and emits a
// stable environment. The last inherited occurrence wins.
func Merge(base []string, layers ...map[string]string) []string {
	inherited := make(map[string]string)

	for _, entry := range base {
		key, value, ok := strings.Cut(entry, "=")
		if runtime.GOOS == "windows" && strings.HasPrefix(entry, "=") {
			key, value, ok = strings.Cut(entry[1:], "=")
			key = "=" + key
		}

		if ok && key != "" {
			inherited[Key(key)] = value
		}
	}

	values := Values(append([]map[string]string{inherited}, layers...)...)
	keys := make([]string, 0, len(values))

	for key := range values {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	entries := make([]string, 0, len(keys))

	for _, key := range keys {
		entries = append(entries, key+"="+values[key])
	}

	return entries
}

// ValidateAliases rejects conflicting spellings within one explicit layer.
// Repeated aliases with the same value preserve an unambiguous declaration.
func ValidateAliases(values map[string]string) error {
	if runtime.GOOS != "windows" {
		return nil
	}

	keys := make([]string, 0, len(values))

	for key := range values {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	seen := make(map[string]string)

	for _, key := range keys {
		canonical := Key(key)
		if previous, exists := seen[canonical]; exists && values[previous] != values[key] {
			return fmt.Errorf("environment variables %q and %q have conflicting values for the same Windows key", previous, key)
		}

		seen[canonical] = key
	}

	return nil
}
