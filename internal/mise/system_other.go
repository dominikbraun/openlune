//go:build !windows

package mise

// Unused on Unix; controlledEnvironment preserves the Unix environment contract.
func windowsRoot() string { return "" }
