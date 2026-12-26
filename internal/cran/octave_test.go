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

func TestOctaveLowercaseKeywords(t *testing.T) {
	t.Parallel()

	result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(
		"name: hello\nversion: 1.0.0\nlicense: GPLv3+\ndepends: octave (>= 4.0.0), signal (>= 1.4.0)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Ecosystem != "octave" || result.Name != "hello" || result.Version != "1.0.0" {
		t.Errorf("result = %+v", result)
	}
	if len(result.Licenses) != 1 || result.Licenses[0] != "GPLv3+" {
		t.Errorf("licenses = %v", result.Licenses)
	}
	if len(result.Requirements) != 1 || result.Requirements[0].Constraint != ">= 4.0.0" {
		t.Errorf("requirements = %+v", result.Requirements)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "signal" {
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
		"lowercase keywords":       {"name: demo\nversion: 1\n", true},
		"mixed case keywords":      {"NAME: demo\nVersion: 1\n", true},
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

func TestOctaveTrimsTheKeyword(t *testing.T) {
	t.Parallel()

	result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte("Name : control\nVersion : 1.0.0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Ecosystem != "octave" || result.Name != "control" || result.Version != "1.0.0" {
		t.Errorf("result = %q %q %q, want octave control 1.0.0", result.Ecosystem, result.Name, result.Version)
	}
}

func TestOctaveSkipsCommentLines(t *testing.T) {
	t.Parallel()

	result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(
		"Name: demo\nDepends: octave (>= 4.0.0),\n# Note: not a field\n signal (>= 1.4.0)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "signal" {
		t.Errorf("dependencies = %+v, want signal from the continuation after the comment", result.Dependencies)
	}
	if len(result.Requirements) != 1 || result.Requirements[0].Constraint != ">= 4.0.0" {
		t.Errorf("requirements = %+v", result.Requirements)
	}
}

func TestOctaveKeepsTheFirstOccurrenceOfAKeyword(t *testing.T) {
	t.Parallel()

	for range 20 {
		result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(
			"Name: a\nNAME: b\n c\nVersion: 1\nversion: 2\n"))
		if err != nil {
			t.Fatal(err)
		}
		if result.Name != "a c" || result.Version != "1" {
			t.Fatalf("name %q version %q, want %q and 1: the first value wins and a repeat's continuation lines are appended to it", result.Name, result.Version, "a c")
		}
	}
}

func TestOctaveLowercasesTheNameAndDepends(t *testing.T) {
	t.Parallel()

	result, err := (&descriptionParser{}).Parse("DESCRIPTION", []byte(
		"Name: Control\nVersion: 1\nDepends: Octave (>= 4.0.0), Signal (>= 1.4.0)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "control" {
		t.Errorf("name = %q, want control", result.Name)
	}
	if len(result.Requirements) != 1 || result.Requirements[0].Constraint != ">= 4.0.0" {
		t.Errorf("requirements = %+v", result.Requirements)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "signal" || result.Dependencies[0].Version != ">= 1.4.0" {
		t.Errorf("dependencies = %+v, want signal (>= 1.4.0)", result.Dependencies)
	}
}
