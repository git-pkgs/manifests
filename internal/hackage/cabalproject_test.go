package hackage

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestCabalProject(t *testing.T) {
	content, err := os.ReadFile("../../testdata/hackage/cabal.project")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&cabalProjectParser{}).Parse("cabal.project", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	remote := "https://example.com/packages/remote-0.1.0.tar.gz"
	network := "https://github.com/haskell/network.git"
	networkTag := "4ee12ea8e4b6f9c1c6e7a2f3b5d8e9a0b1c2d3e4"
	want := []core.Dependency{
		{Name: remote, Scope: core.Runtime, Direct: true, NoPURL: true, Source: core.Source{Kind: core.SourceURL, Value: remote}},
		{Name: "QuickCheck", Scope: core.Runtime, Direct: true},
		{Name: "hspec-discover", Version: "==2.11.*", Scope: core.Runtime, Direct: true},
		{Name: "aeson", Version: "==2.2.3.0", Scope: core.Runtime},
		{Name: "text", Version: ">=2.0 && <2.2", Scope: core.Runtime},
		{Name: "Cabal", Version: ">=3.10", Scope: core.Build},
		{
			Name: network + "/network", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGit, Value: network, Ref: networkTag, Rel: "network"},
		},
		{
			Name: network + "/network-bsd", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGit, Value: network, Ref: networkTag, Rel: "network-bsd"},
		},
		{
			Name: "https://hg.example.com/legacy", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceURL, Value: "https://hg.example.com/legacy", Branch: "stable"},
		},
		{Name: "Win32", Version: ">=2.13", Scope: core.Runtime, Marker: "os(windows)"},
		{Name: "unix", Version: "^>=2.8", Scope: core.Runtime, Marker: "!(os(windows)) && impl(ghc >= 9.6)"},
		{Name: "unix-compat", Scope: core.Runtime, Direct: true, Marker: "!(os(windows)) && !(impl(ghc >= 9.6))"},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	if len(res.Declarations) != len(want) {
		t.Fatalf("declarations = %+v", res.Declarations)
	}
	if got := res.Declarations[3]; got.Location != "constraints/aeson" || got.Requirement != "any.aeson ==2.2.3.0" || got.Direct {
		t.Errorf("constraint declaration = %+v", got)
	}
	if got := res.Declarations[6]; got.Location != "source-repository-package/https:%2F%2Fgithub.com%2Fhaskell%2Fnetwork.git%2Fnetwork" {
		t.Errorf("repository declaration = %+v", got)
	}
}

func TestCabalProjectEdgeCases(t *testing.T) {
	content := "-- comment\r\n" +
		"constraints:\r\n" +
		"  foo:setup.Cabal >=3,\r\n" +
		"  bar -any,\r\n" +
		"  baz source,\r\n" +
		"  text (>=2.0 && <2.1) || ==2.2\r\n" +
		"extra-packages: good, bad name-1.0\r\n" +
		"source-repository-package\r\n" +
		"  type: git\r\n" +
		"  tag: missing-location\r\n" +
		"if flag(dev)\r\n" +
		"  if os(linux) || os(osx)\r\n" +
		"    constraints: posix-paths >=0.3\r\n"
	res, err := (&cabalProjectParser{}).Parse("cabal.project", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{
		{Name: "Cabal", Version: ">=3", Scope: core.Build},
		{Name: "text", Version: "(>=2.0 && <2.1) || ==2.2", Scope: core.Runtime},
		{Name: "good", Scope: core.Runtime, Direct: true},
		{Name: "posix-paths", Version: ">=0.3", Scope: core.Runtime, Marker: "flag(dev) && (os(linux) || os(osx))"},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestCabalProjectEmpty(t *testing.T) {
	res, err := (&cabalProjectParser{}).Parse("cabal.project", []byte("packages: .\n"))
	if err != nil || len(res.Dependencies) != 0 {
		t.Errorf("result = %+v, %v", res, err)
	}
}
