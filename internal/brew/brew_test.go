package brew

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestBrewfile(t *testing.T) {
	content, err := os.ReadFile("../../testdata/brew/Brewfile")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &brewfileParser{}
	res, err := parser.Parse("Brewfile", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 6 packages
	expected := []string{
		"markdownlint-cli",
		"shellcheck",
		"shfmt",
		"swiftformat",
		"peripheryapp/periphery", // tap
		"periphery",              // cask
	}

	for _, name := range expected {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}

	// Verify comment was filtered out
	if _, ok := depMap["swiftlint"]; ok {
		t.Error("commented swiftlint should not be included")
	}
}

func TestBrewfileLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/brew/Brewfile.lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &brewfileLockParser{}
	res, err := parser.Parse("Brewfile.lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 5 {
		t.Fatalf("expected 5 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 5 packages with versions
	expected := map[string]string{
		"markdownlint-cli": "0.32.2",
		"shellcheck":       "0.8.0",
		"shfmt":            "3.5.1",
		"swiftformat":      "0.49.18",
		"periphery":        "2.9.0",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestBrewfileLockBottles(t *testing.T) {
	const content = `{"entries": {"brew": {
		"several": {"version": "1.0", "bottle": {"files": {
			"sonoma": {"sha256": "cc"},
			"arm64_sonoma": {"sha256": "aa"},
			"monterey": {"sha256": ""},
			"big_sur": {"sha256": "bb"},
			"x86_64_linux": {"sha256": "dd"}
		}}},
		"all": {"version": "2.0", "bottle": {"files": {"all": {"sha256": "ee"}}}},
		"none": {"version": "3.0", "bottle": false},
		"missing": {"version": "4.0"}
	}}}`
	sha256 := func(platform, digest string) core.ArtifactIntegrity {
		return core.ArtifactIntegrity{Artifact: platform, Algorithm: "sha256", Digest: digest}
	}
	want := map[string]core.Dependency{
		"several": {Name: "several", Version: "1.0", Scope: core.Runtime, Direct: true, Integrity: "sha256-aa", Artifacts: []core.ArtifactIntegrity{
			sha256("arm64_sonoma", "aa"), sha256("big_sur", "bb"), sha256("sonoma", "cc"), sha256("x86_64_linux", "dd"),
		}},
		"all": {Name: "all", Version: "2.0", Scope: core.Runtime, Direct: true, Integrity: "sha256-ee", Artifacts: []core.ArtifactIntegrity{
			sha256("all", "ee"),
		}},
		"none":    {Name: "none", Version: "3.0", Scope: core.Runtime, Direct: true},
		"missing": {Name: "missing", Version: "4.0", Scope: core.Runtime, Direct: true},
	}

	// The bottles are read into a map, so one run could be right by chance.
	for range 20 {
		res, err := (&brewfileLockParser{}).Parse("Brewfile.lock.json", []byte(content))
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		got := make(map[string]core.Dependency)
		for _, d := range res.Dependencies {
			got[d.Name] = d
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v\nwant %+v", got, want)
		}
	}
}

func TestBrewfileLockRejectsOtherBottleValues(t *testing.T) {
	for _, bottle := range []string{`true`, `"false"`, `[]`, `{"files": false}`} {
		content := `{"entries": {"brew": {"p": {"version": "1.0", "bottle": ` + bottle + `}}}}`
		if _, err := (&brewfileLockParser{}).Parse("Brewfile.lock.json", []byte(content)); err == nil {
			t.Errorf("bottle %s: no error", bottle)
		}
	}
}
