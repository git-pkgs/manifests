package hackage

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestStackYAML(t *testing.T) {
	content, err := os.ReadFile("../../testdata/hackage/stack.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&stackYAMLParser{}).Parse("stack.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	stackGit := "https://github.com/commercialhaskell/stack.git"
	archive := "https://example.com/packages/vendored-1.2.3.tar.gz"
	want := []core.Dependency{
		{Name: "acme-missiles", Version: "0.3", Scope: core.Runtime, Direct: true},
		{Name: "text", Version: "2.0.2", Scope: core.Runtime, Direct: true, Integrity: "sha256-6c9d72b70783a80e6d6e2b1def29defbd4f5c57e5c9a4c3a1d4b1234567890ef"},
		{Name: "servant", Version: "0.20.1", Scope: core.Runtime, Direct: true},
		{
			Name: stackGit + "/pantry", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGit, Value: stackGit, Ref: "e7b331f14bcffb8367cd58fbfc8b40ec7642100a", Rel: "pantry"},
		},
		{
			Name: stackGit + "/hpack", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGit, Value: stackGit, Ref: "e7b331f14bcffb8367cd58fbfc8b40ec7642100a", Rel: "hpack"},
		},
		{
			Name: "snoyberg/http-client", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGitHub, Value: "snoyberg/http-client", Ref: "a5f4f30f01366738f913968163d856366d7e0342"},
		},
		{
			Name: archive, Scope: core.Runtime, Direct: true, NoPURL: true,
			Integrity: "sha256-2d91e135bf72d31a410b17c16da610a82cb55f6b0477d1a902134b24a455b8b3",
			Source:    core.Source{Kind: core.SourceURL, Value: archive},
		},
		{
			Name: "./vendor/local-lib", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "./vendor/local-lib"},
		},
		{
			Name: "my-package", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "my-package"},
		},
		{
			Name: "dir3/my-other-package", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "dir3/my-other-package"},
		},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	if len(res.Declarations) != len(want) {
		t.Fatalf("declarations = %+v", res.Declarations)
	}
	if got := res.Declarations[1]; got.Location != "extra-deps/text" || got.Requirement != "text-2.0.2@sha256:6c9d72b70783a80e6d6e2b1def29defbd4f5c57e5c9a4c3a1d4b1234567890ef,6789" {
		t.Errorf("hackage declaration = %+v", got)
	}
	if got := res.Declarations[3]; got.Location != "extra-deps/https:%2F%2Fgithub.com%2Fcommercialhaskell%2Fstack.git%2Fpantry" || got.Requirement != "" {
		t.Errorf("git declaration = %+v", got)
	}
}

func TestStackYAMLEdgeCases(t *testing.T) {
	content := `extra-deps:
- file:///opt/haskell/local-pkg
- hackage: old-style-1.0@sha256:abc123,10
- hackage: no-version
- vendor/pkg-1.0
- url: ../archives/pkg-1.0.tar.gz
  subdir: pkg
- github: owner/repo
- unknown: value
- ""
- 42
`
	res, err := (&stackYAMLParser{}).Parse("stack.yaml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{
		{
			Name: "file:///opt/haskell/local-pkg", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "/opt/haskell/local-pkg"},
		},
		{Name: "old-style", Version: "1.0", Scope: core.Runtime, Direct: true, Integrity: "sha256-abc123"},
		{
			Name: "vendor/pkg-1.0", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "vendor/pkg-1.0"},
		},
		{
			Name: "../archives/pkg-1.0.tar.gz/pkg", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: "../archives/pkg-1.0.tar.gz", Rel: "pkg"},
		},
		{
			Name: "owner/repo", Scope: core.Runtime, Direct: true, NoPURL: true,
			Source: core.Source{Kind: core.SourceGitHub, Value: "owner/repo"},
		},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestStackYAMLWithoutExtraDeps(t *testing.T) {
	res, err := (&stackYAMLParser{}).Parse("stack.yaml", []byte("resolver: lts-22.6\npackages:\n- .\n"))
	if err != nil || len(res.Dependencies) != 0 {
		t.Errorf("result = %+v, %v", res, err)
	}
}

func TestStackYAMLInvalid(t *testing.T) {
	if _, err := (&stackYAMLParser{}).Parse("stack.yaml", []byte("extra-deps: [unclosed")); err == nil {
		t.Error("expected a parse error")
	}
}
