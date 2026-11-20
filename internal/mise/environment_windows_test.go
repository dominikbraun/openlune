package mise

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/processenv"
)

func TestWindowsManagedEnvironment(t *testing.T) {
	directory := t.TempDir()
	environment := processenv.Values(entriesMap(controlledEnvironment(directory, filepath.Join(directory, "home"))))
	for _, key := range []string{"HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "SYSTEMROOT", "COMSPEC", "PATHEXT", "PATH"} {
		if environment[key] == "" {
			t.Errorf("missing %s", key)
		}
	}

	for _, key := range []string{"Path", "home", "mise_data_dir", "UserProfile", "appdata", "SystemRoot"} {
		if err := ValidateEnvironment(map[string]string{key: "unmanaged"}); err == nil {
			t.Errorf("accepted reserved alias %s", key)
		}
	}
	launch, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), map[string]string{"Path": environment["PATH"], "TOOL_SETTING": "yes"}, map[string]string{"tool_setting": "override", "TEMP": `D:\scratch`, "PATHEXT": ".EXE;.CMD", "COMSPEC": `D:\custom\cmd.exe`})
	if err != nil {
		t.Fatal(err)
	}
	values := entriesMap(launch)
	if values["TEMP"] != `D:\scratch` || values["PATHEXT"] != ".EXE;.CMD" || values["COMSPEC"] != `D:\custom\cmd.exe` {
		t.Fatalf("explicit runtime settings lost: %q", launch)
	}

	if values["TOOL_SETTING"] != "override" {
		t.Fatalf("override lost: %q", launch)
	}

	if !safeRelative(filepath.Join("data", "installed", "bin")) {
		t.Fatal("native relative directory rejected")
	}

	if !savedRelative("data/installed/bin") || savedRelative(`data\installed\bin`) {
		t.Fatal("saved path encoding confused with native paths")
	}

	for _, path := range []string{`C:\outside`, `C:relative`, `\\host\share`, `..\outside`} {
		if safeRelative(path) {
			t.Errorf("accepted escaping path %q", path)
		}
	}
}

func entriesMap(entries []string) map[string]string {
	result := make(map[string]string)
	for _, entry := range entries {
		key, value, _ := strings.Cut(entry, "=")
		result[processenv.Key(key)] = value
	}

	return result
}

func TestWindowsReportedInstallationPaths(t *testing.T) {
	directory := t.TempDir()
	installation := filepath.Join(directory, "data", "installs", "tool", "version")
	for _, name := range []string{installation, filepath.ToSlash(installation), strings.ToUpper(installation)} {
		got, err := installationPath(directory, name)
		if err != nil {
			t.Fatalf("native installation %q: %v", name, err)
		}

		if strings.Contains(got, `\`) || !strings.EqualFold(got, "data/installs/tool/version") {
			t.Fatalf("saved installation encoding %q", got)
		}
	}
	installations := []ToolInstallation{{
		Tool:            "node",
		ResolvedVersion: "24.22.3",
		Path:            "data/installs/Node/24.22.3",
	}}
	requirements := []ToolRequirement{{
		Tool:           "node",
		VersionRequest: "24.22.3",
	}}

	if _, err := InstallationPaths(installations, map[string]string{"node": "data/installs/node/24.22.3"}, requirements); err != nil {
		t.Fatalf("case-alias requirement binding: %v", err)
	}

	for _, name := range []string{`C:relative`, `\\server\share\outside`, filepath.Join(directory, "data", "..", "outside")} {
		if _, err := installationPath(directory, name); err == nil {
			t.Errorf("outside installation accepted: %q", name)
		}
	}
}

func TestWindowsDiscoveredAliases(t *testing.T) {
	directory := t.TempDir()
	path := strings.Join(SystemDirectories(), ";")
	if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), map[string]string{"PATH": path, "Path": path + ";elsewhere"}, nil); err == nil {
		t.Fatal("conflicting discovered PATH aliases accepted")
	}

	if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), map[string]string{"PATH": path, "Path": path}, nil); err != nil {
		t.Fatalf("equivalent discovered PATH aliases rejected: %v", err)
	}

	if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), map[string]string{"PATH": path}, map[string]string{"SETTING": "one", "setting": "two"}); err == nil {
		t.Fatal("conflicting override aliases accepted")
	}
}

func TestWindowsControlledDirectoryAliases(t *testing.T) {
	directory := t.TempDir()
	discovered := entriesMap(controlledEnvironment(directory, filepath.Join(directory, "home")))
	for _, key := range []string{"HOME", "USERPROFILE", "SYSTEMROOT", "HOMEDRIVE", "HOMEPATH", "MISE_DATA_DIR"} {
		discovered[key] = strings.ToUpper(filepath.ToSlash(discovered[key]))
	}

	if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), discovered, nil); err != nil {
		t.Fatalf("equivalent managed directory spelling rejected: %v", err)
	}

	for _, key := range []string{"HOME", "USERPROFILE", "SYSTEMROOT", "HOMEDRIVE", "HOMEPATH", "MISE_DATA_DIR"} {
		changed := make(map[string]string)
		for name, value := range discovered {
			changed[name] = value
		}

		changed[key] += "-redirected"
		if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), changed, nil); err == nil {
			t.Errorf("managed %s redirect accepted", key)
		}
	}

	discovered["MISE_AUTO_INSTALL"] = "FALSE"
	if _, err := LaunchEnvironment(directory, filepath.Join(directory, "home"), discovered, nil); err == nil {
		t.Fatal("non-path mise setting was normalized")
	}
}
