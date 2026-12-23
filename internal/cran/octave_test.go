package cran

import (
	"os"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parseOctaveFixture(t *testing.T, name string) *core.Result {
	t.Helper()
	content, err := os.ReadFile("../../testdata/octave/" + name)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (&descriptionParser{}).Parse("DESCRIPTION", content)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestOctaveDescriptionWithPackageDependency(t *testing.T) {
	t.Parallel()

	result := parseOctaveFixture(t, "statistics.DESCRIPTION")
	if result.Ecosystem != "octave" || result.Name != "statistics" || result.Version != "2.1.4" {
		t.Errorf("identity = %q %q %q", result.Ecosystem, result.Name, result.Version)
	}
	if len(result.Licenses) != 1 || result.Licenses[0] != "GPLv3+" {
		t.Errorf("licenses = %v", result.Licenses)
	}
	wantRequirement := core.Requirement{Kind: core.RequirementRuntime, Name: "octave", Constraint: ">= 11.1.0"}
	if len(result.Requirements) != 1 || result.Requirements[0] != wantRequirement {
		t.Errorf("requirements = %+v, want %+v", result.Requirements, wantRequirement)
	}
	if len(result.Dependencies) != 1 {
		t.Fatalf("dependencies = %+v, want datatypes only", result.Dependencies)
	}
	dependency := result.Dependencies[0]
	if dependency.Name != "datatypes" || dependency.Version != ">=1.5.0" || dependency.Scope != core.Runtime || !dependency.Direct {
		t.Errorf("dependency = %+v", dependency)
	}
}

func TestOctaveDescriptionWithOnlyTheInterpreterRequirement(t *testing.T) {
	t.Parallel()

	result := parseOctaveFixture(t, "pkg-control.DESCRIPTION")
	if result.Ecosystem != "octave" || result.Name != "control" || result.Version != "4.3.0+" {
		t.Errorf("identity = %q %q %q", result.Ecosystem, result.Name, result.Version)
	}
	if len(result.Dependencies) != 0 {
		t.Errorf("dependencies = %+v, want none", result.Dependencies)
	}
	if len(result.Requirements) != 1 || result.Requirements[0].Constraint != ">= 6.4.0" {
		t.Errorf("requirements = %+v", result.Requirements)
	}
	if want := "GPLv3-or-later, BSD 3-Clause License (SLICOT files)"; len(result.Licenses) != 1 || result.Licenses[0] != want {
		t.Errorf("licenses = %v, want the whole field as one value %q", result.Licenses, want)
	}
}

func TestOctaveBuildRequires(t *testing.T) {
	t.Parallel()

	result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(
		"Name: demo\nVersion: 1.0.0\nDepends: octave (>= 6.1.0), signal (>= 1.4.0)\nBuildRequires: struct (>= 1.0.0)\n"))
	if err != nil {
		t.Fatal(err)
	}
	scopes := map[string]core.Scope{}
	for _, dependency := range result.Dependencies {
		scopes[dependency.Name] = dependency.Scope
	}
	if len(scopes) != 2 || scopes["signal"] != core.Runtime || scopes["struct"] != core.Build {
		t.Errorf("dependencies = %+v", result.Dependencies)
	}
}

func TestDescriptionFormatDetection(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		content string
		octave  bool
	}{
		"octave":                   {"Name: demo\nVersion: 1\n", true},
		"r":                        {"Package: demo\nVersion: 1\n", false},
		"both fields read as r":    {"Package: demo\nName: Demo Package\nVersion: 1\n", false},
		"neither reads as r":       {"Version: 1\nTitle: x\n", false},
		"empty reads as r":         {"", false},
		"name only inside a value": {"Package: demo\nTitle: A Name: thing\n", false},
	} {
		result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(tc.content))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := result.Ecosystem == "octave"; got != tc.octave {
			t.Errorf("%s: octave = %v, want %v", name, got, tc.octave)
		}
	}
}
