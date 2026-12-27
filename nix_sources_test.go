package manifests

import (
	"errors"
	"os"
	"testing"
)

func TestNPinsSources(t *testing.T) {
	content, err := os.ReadFile("testdata/npins/sources.json")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Parse("npins/sources.json", content)
	if err != nil {
		t.Fatal(err)
	}
	if result.Ecosystem != "nix" || result.Kind != Lockfile || len(result.Dependencies) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	channel, git := result.Dependencies[0], result.Dependencies[1]
	if channel.Name != "nixpkgs" || channel.Version != "" ||
		channel.Integrity != "sha256-YN/Ciidm+A0fmJPWlHBGvVkcarYWSC+s3NTPk/P+q3c=" {
		t.Errorf("channel pin = %+v", channel)
	}
	const rev = "b1d9ab70662946ef0850d488da1c9019f3a9752a"
	if git.Name != "numtide/flake-utils" || git.Version != rev ||
		git.PURL != "pkg:nix/numtide%2Fflake-utils@"+rev ||
		git.Integrity != "sha256-SZ5L6eA7HJ/nmkzGG7/ISclqe6oZdOZTNoesiInkXPQ=" {
		t.Errorf("git pin = %+v", git)
	}
}

func TestNivSources(t *testing.T) {
	content, err := os.ReadFile("testdata/nix/sources.json")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Parse("project/nix/sources.json", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("niv dependencies = %+v", result.Dependencies)
	}
}

func TestNixSourcesPaths(t *testing.T) {
	for _, name := range []string{"nix/sources.json", "sub/nix/sources.json", "npins/sources.json", "sub/npins/sources.json"} {
		matches := IdentifyAll(name)
		if len(matches) != 1 || matches[0].Ecosystem != "nix" || matches[0].Kind != Lockfile {
			t.Errorf("IdentifyAll(%q) = %+v", name, matches)
		}
	}
	for _, name := range []string{"sources.json", "other/sources.json", "unix/sources.json", "my-npins/sources.json", "nix/sub/sources.json"} {
		if _, _, ok := Identify(name); ok {
			t.Errorf("unexpected match for %q", name)
		}
	}
}

func TestNPinsVersions(t *testing.T) {
	result, err := Parse("project/npins/sources.json", []byte(`{
		"version": 8,
		"pins": {
			"release": {
				"type": "GitRelease",
				"repository": {"type": "GitLab", "repo_path": "team/sub/project"},
				"version": "v1.0.0",
				"revision": "abc123"
			},
			"tool": {"type": "PyPi", "name": "tool", "version": "2.3.4"},
			"image": {"type": "Container", "image_name": "example", "image_digest": "sha256:0123"}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"team/sub/project": "abc123", "tool": "2.3.4", "image": "sha256:0123"}
	if len(result.Dependencies) != len(want) {
		t.Fatalf("dependencies = %+v", result.Dependencies)
	}
	for _, dep := range result.Dependencies {
		if v, ok := want[dep.Name]; !ok || dep.Version != v || dep.Scope != Runtime {
			t.Errorf("unexpected dependency: %+v", dep)
		}
		delete(want, dep.Name)
	}
}

func TestNPinsStructure(t *testing.T) {
	for _, content := range []string{`{"version": 5}`, `{"pins":null}`, `{"pins":[]}`, `{"pins":{"invalid":null}}`, `{`} {
		_, err := Parse("npins/sources.json", []byte(content))
		var parseErr *ParseError
		if !errors.As(err, &parseErr) || parseErr.Filename != "npins/sources.json" {
			t.Errorf("Parse(%s) error = %v, want ParseError with filename", content, err)
		}
	}
	result, err := Parse("npins/sources.json", []byte(`{"version": 5, "pins":{}}`))
	if err != nil || len(result.Dependencies) != 0 {
		t.Fatalf("empty pins: %+v, %v", result, err)
	}
}
