package credentialstore

import (
	"errors"
	"os/exec"
	"strings"
)

// Exists asks Keychain for the item's attributes only. Unlike reading the
// value, that needs no unlocked keychain and so cannot raise an unlock prompt.
// Only security's item-not-found result is absence; any other failure, such as
// a missing keychain, means the store could not answer.
func (OS) Exists(name string) (bool, error) {
	output, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", Service, "-a", storageName(name)).CombinedOutput()
	if err == nil {
		return true, nil
	}

	var exit *exec.ExitError

	if errors.As(err, &exit) && exit.ExitCode() == 44 && strings.Contains(string(output), "The specified item could not be found") {
		return false, nil
	}

	return false, ErrUnavailable
}
