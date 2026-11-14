package mise

import "golang.org/x/sys/windows"

func windowsRoot() string {
	root, err := windows.GetWindowsDirectory()
	if err != nil {
		return ""
	}

	return root
}
