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

func readAlireFixture(t *testing.T, name string) *core.Result {
	t.Helper()
	content, err := os.ReadFile("../../testdata/alire/" + name)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (&alireParser{}).Parse("alire.toml", content)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

type markedDependency struct{ name, marker string }

func markedDependencies(t *testing.T, result *core.Result) map[markedDependency]core.Dependency {
	t.Helper()
	got := map[markedDependency]core.Dependency{}
	for _, dependency := range result.Dependencies {
		key := markedDependency{dependency.Name, dependency.Marker}
		if _, duplicate := got[key]; duplicate {
			t.Errorf("duplicate dependency %v", key)
		}
		got[key] = dependency
		if !dependency.Direct || dependency.Scope != core.Runtime {
			t.Errorf("%s must be a direct runtime dependency: %+v", dependency.Name, dependency)
		}
	}
	return got
}

func TestAlireIndexManifestWithDefaultBranch(t *testing.T) {
	t.Parallel()

	result := readAlireFixture(t, "utilada_aws-2.7.0.toml")
	if result.Name != "utilada_aws" || result.Version != "2.7.0" || !slices.Equal(result.Licenses, []string{"Apache-2.0"}) {
		t.Errorf("identity = %q %q %v", result.Name, result.Version, result.Licenses)
	}
	got := markedDependencies(t, result)
	want := map[markedDependency]string{
		{"utilada", ""}:            "^2.7.0",
		{"aws", "os=windows"}:      "^23.0.0",
		{"xmlada", "os=windows"}:   "^23.0.0",
		{"gnatcoll", "os=windows"}: "^23.0.0",
		{"aws", "os=..."}:          "^24.0.0",
		{"xmlada", "os=..."}:       "^24.0.0",
		{"gnatcoll", "os=..."}:     "^24.0.0",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(got), len(want), result.Dependencies)
	}
	for key, version := range want {
		if got[key].Version != version {
			t.Errorf("%v = %q, want %q", key, got[key].Version, version)
		}
	}
	if len(result.Declarations) != len(result.Dependencies) {
		t.Errorf("declarations = %d, dependencies = %d", len(result.Declarations), len(result.Dependencies))
	}
}

func TestAlireIndexManifestWithAlternationKeys(t *testing.T) {
	t.Parallel()

	result := readAlireFixture(t, "mcp2221-2.22792.1.toml")
	if result.Name != "mcp2221" || !slices.Equal(result.Licenses, []string{"BSD-1-Clause"}) {
		t.Errorf("identity = %q %v", result.Name, result.Licenses)
	}
	got := markedDependencies(t, result)
	want := []markedDependency{
		{"libhidapi", "os=linux"},
		{"libusb", "os=linux"},
		{"libhidapi", "distribution=homebrew|macports"},
		{"libusb", "distribution=homebrew|macports"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %v", result.Dependencies, want)
	}
	for _, key := range want {
		if got[key].Version != "*" {
			t.Errorf("%v = %+v, want version *", key, got[key])
		}
	}
}

func TestAlirePins(t *testing.T) {
	t.Parallel()

	result := parseAlire(t, `
name = "app"
[[depends-on]]
local = "^1"
remote = "*"
pinned = "^2"
plain = "^3"

[pins]
local = { path = "../local" }
remote = { url = "https://github.com/example/remote", commit = "1111111111111111111111111111111111111111", branch = "main", subdir = "sub" }
pinned = { version = "1.2+hotfix-1" }
ignored = { unknown = true }
`)
	got := markedDependencies(t, result)
	if source := got[markedDependency{"local", ""}].Source; source.Kind != core.SourcePath || source.Value != "../local" {
		t.Errorf("local source = %+v", source)
	}
	wantGit := core.Source{Kind: core.SourceGit, Value: "https://github.com/example/remote",
		Branch: "main", Ref: "1111111111111111111111111111111111111111", Rel: "sub"}
	if source := got[markedDependency{"remote", ""}].Source; source != wantGit {
		t.Errorf("remote source = %+v, want %+v", source, wantGit)
	}
	for _, name := range []string{"pinned", "plain"} {
		if source := got[markedDependency{name, ""}].Source; source != (core.Source{}) {
			t.Errorf("%s must have no source, got %+v", name, source)
		}
	}
	byName := map[string]core.Replacement{}
	for _, replacement := range result.Replacements {
		byName[replacement.Name] = replacement
	}
	if len(byName) != 3 {
		t.Fatalf("replacements = %+v, want local, remote and pinned", result.Replacements)
	}
	if pinned := byName["pinned"]; pinned.ReplacementVersion != "1.2+hotfix-1" || pinned.Source != (core.Source{}) {
		t.Errorf("a version pin sets only ReplacementVersion, got %+v", pinned)
	}
	if byName["local"].ReplacementVersion != "" || byName["remote"].ReplacementVersion != "" {
		t.Errorf("path and url pins have no ReplacementVersion: %+v", result.Replacements)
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
