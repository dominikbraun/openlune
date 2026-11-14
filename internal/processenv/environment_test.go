package processenv

import (
	"reflect"
	"runtime"
	"testing"
)

func TestLayerPrecedence(t *testing.T) {
	base := []string{"SETTING=old", "SETTING=inherited", "OTHER=preserved"}
	got := Merge(base, map[string]string{"SETTING": "server"}, map[string]string{"SETTING": "initializer"})
	want := []string{"OTHER=preserved", "SETTING=initializer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment %q, want %q", got, want)
	}
}

func TestHostKeySemantics(t *testing.T) {
	got := Merge([]string{"Path=inherited", "PATH=last"}, map[string]string{"path": "explicit"})
	if runtime.GOOS == "windows" {
		if !reflect.DeepEqual(got, []string{"PATH=explicit"}) {
			t.Fatalf("Windows aliases survived: %q", got)
		}
	} else if len(got) != 3 {
		t.Fatalf("Unix case-distinct keys lost: %q", got)
	}
}

func TestAmbiguousMapOrderIsStable(t *testing.T) {
	values := map[string]string{"SETTING": "one", "setting": "two"}
	expected := Merge(nil, values)
	for range 50 {
		if got := Merge(nil, values); !reflect.DeepEqual(got, expected) {
			t.Fatalf("map iteration changed environment: %q vs %q", got, expected)
		}
	}
}

func TestWindowsDriveContext(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows inherited drive context")
	}
	got := Merge([]string{`=C:=C:\work`, "OTHER=preserved"})
	if !reflect.DeepEqual(got, []string{`=C:=C:\work`, "OTHER=preserved"}) {
		t.Fatalf("drive context lost: %q", got)
	}
}

func TestValidateAliases(t *testing.T) {
	conflicting := map[string]string{"SETTING": "one", "setting": "two"}
	err := ValidateAliases(conflicting)
	if (err != nil) != (runtime.GOOS == "windows") {
		t.Fatalf("host alias validation: %v", err)
	}

	if err := ValidateAliases(map[string]string{"SETTING": "same", "setting": "same"}); err != nil {
		t.Fatalf("equivalent aliases rejected: %v", err)
	}
}
