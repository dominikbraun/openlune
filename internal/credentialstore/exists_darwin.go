package credentialstore

import (
	"os/exec"
	"strings"
)

// Exists asks Keychain for the item's attributes only. Unlike reading the
// value, that needs no unlocked keychain and so cannot raise an unlock prompt.
func (OS) Exists(name string) (bool, error) {
	output, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", Service, "-a", storageName(name)).CombinedOutput()
	if err == nil {
		return true, nil
	}

	if strings.Contains(string(output), "could not be found") {
		return false, nil
	}

	return false, ErrUnavailable
}
