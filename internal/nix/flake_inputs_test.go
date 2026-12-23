package nix

import (
	"strings"
	"testing"
	"time"
)

func parseFlakeNames(t *testing.T, source string) map[string]string {
	t.Helper()
	result, err := (&flakeNixParser{}).Parse("flake.nix", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	versions := make(map[string]string, len(result.Dependencies))
	for _, dependency := range result.Dependencies {
		if _, duplicate := versions[dependency.Name]; duplicate {
			t.Errorf("duplicate dependency %q", dependency.Name)
		}
		if !dependency.Direct {
			t.Errorf("%s must be direct", dependency.Name)
		}
		versions[dependency.Name] = dependency.Version
	}
	return versions
}

func assertFlakeVersions(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for name, version := range want {
		if got[name] != version {
			t.Errorf("%s = %q, want %q (all: %v)", name, got[name], version, got)
		}
	}
}

func TestFlakeNixAttributeSetInput(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs.import-cargo = {
    type = "github";
    owner = "edolstra";
    repo = "import-cargo";
  };

  outputs = { self, import-cargo }: {};
}`), map[string]string{"import-cargo": "github:edolstra/import-cargo"})
}

func TestFlakeNixAttributeSetForms(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs = {
    pinned = { type = "github"; owner = "o"; repo = "r"; ref = "release-1"; };
    revision = { type = "gitlab"; owner = "o"; repo = "r"; rev = "abc123"; };
    registry = { type = "indirect"; id = "nixpkgs"; };
    local = { type = "path"; path = "./vendor/x"; };
    incomplete = { type = "github"; owner = "o"; };
    unknown = { type = "mercurial"; };
  };
  outputs = _: {};
}`), map[string]string{
		"pinned":   "release-1",
		"revision": "abc123",
		"registry": "nixpkgs",
		"local":    "path:./vendor/x",
	})
}

func TestFlakeNixURLNeedNotBeFirst(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    crane = { inputs.nixpkgs.follows = "nixpkgs"; url = "github:ipetkov/crane"; };
  };
}`), map[string]string{
		"nixpkgs": "nixos-unstable",
		"crane":   "github:ipetkov/crane",
	})
}

func TestFlakeNixOnlyReadsInputs(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  description = "inputs are listed below"; # inputs.fake.url = "github:no/no";
  inputs.real.url = "github:o/real";
  outputs = { self, real }: {
    packages.x.url = "github:o/not-an-input";
    other = { url = "github:o/also-not"; };
  };
  extra.inputs.nope.url = "github:o/nope";
}`), map[string]string{"real": "github:o/real"})
}

func TestFlakeNixFollowsOverridesAndOutputsParameters(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs";
    alias.follows = "nixpkgs";
    home-manager = {
      url = "github:nix-community/home-manager";
      inputs.nixpkgs.follows = "nixpkgs";
      inputs.extra.url = "github:o/override-only";
    };
  };
  # Inputs named only as outputs parameters are not reported.
  outputs = { self, nixpkgs, only-in-outputs }: {};
}`), map[string]string{
		"nixpkgs":      "github:NixOS/nixpkgs",
		"home-manager": "github:nix-community/home-manager",
	})
}

func TestFlakeNixSyntaxVariety(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `
let
  system = "x86_64-linux";
  helper = { inputs.fake.url = "github:o/let-only"; };
in
{
  /* inputs.block-comment.url = "github:o/no"; */
  description = ''
    inputs.indented.url = "github:o/no";
  '';
  inputs = {
    "quoted-name".url = "github:o/quoted";
    dynamic.url = "github:o/${"x"}";
    plain = { url = "github:o/plain/main"; flake = false; };
    again.url = "github:o/first";
    again = { url = "github:o/second"; };
    inherit system;
  };
}`), map[string]string{
		"quoted-name": "github:o/quoted",
		"plain":       "main",
		"again":       "github:o/first",
	})
}

func TestFlakeNixMalformedInputNeverFails(t *testing.T) {
	t.Parallel()

	for _, source := range []string{"", "inputs", "{ inputs = { a.url = ", "{ inputs.a.url = \"unterminated", "}}}{{{", "{ /* open",
		"{ ] }", "{ inputs = { a = ); }; }", "{ ) ] ) }", "{ inputs.a.url = \"x\"; ] inputs.b.url = \"y\"; }"} {
		if _, err := (&flakeNixParser{}).Parse("flake.nix", []byte(source)); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}
}

func TestFlakeNixLetBindingsInsideOutputsAreNotInputs(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs.real.url = "github:o/real";
  outputs = { self, real }:
    let
      system = "x86_64-linux";
      inputs.fake.url = "github:o/fake";
    in {};
}`), map[string]string{"real": "github:o/real"})
}

func TestFlakeNixStrayClosersDoNotStallAndKeepLaterInputs(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs.a.url = "github:o/a";
  ] ) 
  inputs.b.url = "github:o/b";
}`), map[string]string{"a": "github:o/a", "b": "github:o/b"})
}

func TestFlakeNixManyBlockCommentsAreLinear(t *testing.T) {
	t.Parallel()

	source := "{ inputs.a.url = \"github:o/a\"; }\n" + strings.Repeat("/**/", 200_000)
	start := time.Now()
	assertFlakeVersions(t, parseFlakeNames(t, source), map[string]string{"a": "github:o/a"})
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("800KB of block comments took %v; tokenizing must be linear", elapsed)
	}
}

func TestFlakeNixRefAndRevForEveryInputShape(t *testing.T) {
	t.Parallel()

	assertFlakeVersions(t, parseFlakeNames(t, `{
  inputs = {
    registry = { type = "indirect"; id = "nixpkgs"; ref = "nixos-23.11"; };
    pinned = { type = "git"; url = "https://example.com/r.git"; ref = "v1"; };
    revision = { type = "git"; url = "https://example.com/s.git"; rev = "abc123"; };
    plain = { type = "git"; url = "https://example.com/t.git"; };
    bare = { type = "indirect"; id = "flake-utils"; };
  };
}`), map[string]string{
		"registry": "nixos-23.11",
		"pinned":   "v1",
		"revision": "abc123",
		"plain":    "https://example.com/t.git",
		"bare":     "flake-utils",
	})
}
