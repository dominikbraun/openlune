package provision

import (
	"fmt"
	"os"
	"path/filepath"
)

// lockInstallation keeps a second apply from replacing a directory another one
// is still installing into: both look like an unfinished installation. The
// operating system releases the lock when the holder exits, so an interrupted
// installation never blocks the next one. The empty lock file stays in place;
// removing it would let two processes hold different files.
func lockInstallation(directory string) (*os.File, error) {
	installations, err := os.OpenRoot(filepath.Dir(directory))
	if err != nil {
		return nil, err
	}
	defer installations.Close()

	file, err := installations.OpenFile(filepath.Base(directory)+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open installation lock for %s: %w", directory, err)
	}

	held, err := tryLock(file)
	if err != nil || !held {
		file.Close()

		if err != nil {
			return nil, fmt.Errorf("lock installation %s: %w", directory, err)
		}

		return nil, fmt.Errorf("another openlune apply is installing into %s; wait for it to finish, then run openlune apply again", directory)
	}

	return file, nil
}
