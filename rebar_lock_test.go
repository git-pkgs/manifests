package manifests

import (
	"os"
	"testing"
)

func TestRebarLockRenamedPackagePURL(t *testing.T) {
	content, err := os.ReadFile("testdata/rebar/rebar.lock")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("rebar.lock", content)
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range got.Dependencies {
		if dep.Name != "jiffy_fork" {
			continue
		}
		if dep.Version != "1.1.1" || dep.PURL != "pkg:hex/jiffy_fork@1.1.1" || dep.Integrity == "" {
			t.Errorf("renamed dependency = %+v", dep)
		}
		return
	}
	t.Errorf("jiffy_fork not found in %+v", got.Dependencies)
}
