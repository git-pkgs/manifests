package alire

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parseAlire(t *testing.T, source string) *core.Result {
	t.Helper()
	result, err := (&alireParser{}).Parse("alire.toml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAlireManifest(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile("../../testdata/alire/alire.toml")
	if err != nil {
		t.Fatal(err)
	}
	result, err := (&alireParser{}).Parse("alire.toml", content)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "hello_app" || result.Version != "1.2.0" {
		t.Errorf("identity = %q %q", result.Name, result.Version)
	}
	if want := []string{"MIT OR Apache-2.0 WITH LLVM-exception", "GPL-3.0-or-later"}; !slices.Equal(result.Licenses, want) {
		t.Errorf("licenses = %v, want %v", result.Licenses, want)
	}

	type key struct{ name, marker string }
	got := map[key]core.Dependency{}
	for _, dependency := range result.Dependencies {
		got[key{dependency.Name, dependency.Marker}] = dependency
		if !dependency.Direct || dependency.Scope != core.Runtime {
			t.Errorf("%s must be a direct runtime dependency: %+v", dependency.Name, dependency)
		}
	}
	for want, version := range map[key]string{
		{"libhello", ""}:          "^1.0.0",
		{"gnat", ""}:              ">=11 | (>=12 & <14)",
		{"simple_components", ""}: "*",
		{"libgtk", "os=linux"}:    "~3.24",
		{"libwin", "os=windows"}:  "^2.0",
	} {
		if got[want].Version != version {
			t.Errorf("%v = %q, want %q (all: %+v)", want, got[want].Version, version, got)
		}
	}
	if len(got) != 5 {
		t.Errorf("got %d dependencies, want 5: %+v", len(got), result.Dependencies)
	}

	if source := got[key{"libhello", ""}].Source; source.Kind != core.SourcePath || source.Value != "../libhello" {
		t.Errorf("libhello source = %+v, want the local pin", source)
	}
	wantGit := core.Source{Kind: core.SourceGit, Value: "https://github.com/example/simple_components",
		Ref: "1111111111111111111111111111111111111111"}
	if source := got[key{"simple_components", ""}].Source; source != wantGit {
		t.Errorf("simple_components source = %+v, want %+v", source, wantGit)
	}
	if source := got[key{"gnat", ""}].Source; source != (core.Source{}) {
		t.Errorf("an unpinned registry dependency has no source, got %+v", source)
	}
	if len(result.Replacements) != 2 || result.Replacements[0].Name != "libhello" || result.Replacements[1].Name != "simple_components" {
		t.Errorf("replacements = %+v, want the two pins in name order", result.Replacements)
	}
	if len(result.Declarations) != len(result.Dependencies) {
		t.Errorf("declarations = %d, dependencies = %d", len(result.Declarations), len(result.Dependencies))
	}
}

func TestAlireDependsOnAsTable(t *testing.T) {
	t.Parallel()

	result := parseAlire(t, `
name = "x"
licenses = "MIT"
[depends-on]
alpha = "^1"
beta = "~2.1"
`)
	if !slices.Equal(result.Licenses, []string{"MIT"}) {
		t.Errorf("a licenses string must become one entry, got %v", result.Licenses)
	}
	if len(result.Dependencies) != 2 || result.Dependencies[0].Name != "alpha" || result.Dependencies[1].Version != "~2.1" {
		t.Errorf("dependencies = %+v", result.Dependencies)
	}
}

func TestAlireNestedCasesAndOddEntries(t *testing.T) {
	t.Parallel()

	result := parseAlire(t, `
[depends-on."case(os)".linux]
a = "^1"
[depends-on."case(os)".linux."case(distribution)".ubuntu]
b = "^2"
[[depends-on."case(os)".macos]]
c = "*"
[depends-on]
not_a_range = { nested = true }
numeric = 3
`)
	got := map[string]string{}
	for _, dependency := range result.Dependencies {
		got[dependency.Name] = dependency.Marker
	}
	want := map[string]string{"a": "os=linux", "b": "os=linux and distribution=ubuntu", "c": "os=macos"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for name, marker := range want {
		if got[name] != marker {
			t.Errorf("%s marker = %q, want %q (all: %v)", name, got[name], marker, got)
		}
	}
}

func TestAlireInvalidAndEmpty(t *testing.T) {
	t.Parallel()

	_, err := (&alireParser{}).Parse("alire.toml", []byte("name = "))
	var parseError *core.ParseError
	if !errors.As(err, &parseError) {
		t.Fatalf("invalid TOML must be a ParseError, got %v", err)
	}
	result := parseAlire(t, "")
	if len(result.Dependencies) != 0 || result.Name != "" {
		t.Errorf("empty manifest = %+v", result)
	}
}
