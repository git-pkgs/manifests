package manifests

import (
	"errors"
	"os"
	"slices"
	"testing"
)

func TestFlixIdentifyAndDiscover(t *testing.T) {
	want := []DiscoveredManifest{
		{Path: "flix.toml", Ecosystem: "flix", Kind: Manifest},
		{Path: "packages.lock", Ecosystem: "flix", Kind: Supplement},
	}
	for _, file := range want {
		eco, kind, ok := Identify(file.Path)
		if !ok || eco != file.Ecosystem || kind != file.Kind {
			t.Errorf("Identify(%q) = %q, %q, %v, want flix %s", file.Path, eco, kind, ok, file.Kind)
		}
	}

	got, warnings := DiscoverManifests(NewFSReader(os.DirFS("testdata/flix")))
	if len(warnings) != 0 {
		t.Fatalf("DiscoverManifests warnings: %v", warnings)
	}
	if !slices.Equal(got, want) {
		t.Errorf("DiscoverManifests() = %+v, want %+v", got, want)
	}
}

func TestFlixManifest(t *testing.T) {
	result := parseFixture(t, "testdata/flix/flix.toml", "flix.toml")
	if result.Ecosystem != "flix" || result.Kind != Manifest || result.Name != "github:acme/trail-map" || result.Version != "0.2.0" {
		t.Errorf("got %s %s %q %q", result.Ecosystem, result.Kind, result.Name, result.Version)
	}
	if !slices.Equal(result.Licenses, []string{"Apache-2.0"}) {
		t.Errorf("Licenses = %v, want [Apache-2.0]", result.Licenses)
	}

	type row struct {
		version, ecosystem, purl string
		kind                     SourceKind
		value                    string
	}
	want := map[string]row{
		"github:acme/geo":        {"1.3.2", "github", "pkg:github/acme/geo", SourceGitHub, "acme/geo"},
		"github:acme/map-tiles":  {"0.4.1", "github", "pkg:github/acme/map-tiles", SourceGitHub, "acme/map-tiles"},
		"com.google.guava:guava": {"33.4.8-jre", "maven", "pkg:maven/com.google.guava/guava", "", ""},
		"renderer.jar":           {"", "", "", SourceURL, "https://downloads.example.org/maps/renderer-2.1.jar"},
	}
	if len(result.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(result.Dependencies), len(want), result.Dependencies)
	}
	for _, dep := range result.Dependencies {
		w, ok := want[dep.Name]
		if !ok {
			t.Errorf("unexpected or duplicate dependency %q", dep.Name)
			continue
		}
		delete(want, dep.Name)
		got := row{dep.Version, dep.Ecosystem, dep.PURL, dep.Source.Kind, dep.Source.Value}
		if got != w {
			t.Errorf("%s = %+v, want %+v", dep.Name, got, w)
		}
		if !dep.DirectKnown || !dep.Direct || dep.NoPURL != (w.purl == "") {
			t.Errorf("%s Direct = %v, NoPURL = %v", dep.Name, dep.Direct, dep.NoPURL)
		}
	}
	if len(result.Declarations) != 4 {
		t.Fatalf("got %d declarations, want 4", len(result.Declarations))
	}
	for i, decl := range result.Declarations {
		dep := result.Dependencies[i]
		if decl.Name != dep.Name || decl.Version != dep.Version || decl.Source != dep.Source ||
			decl.PURL != dep.PURL || decl.Ecosystem != dep.Ecosystem || !decl.Direct || decl.Location == "" {
			t.Errorf("declaration %+v does not match dependency %+v", decl, dep)
		}
	}
}

func TestFlixRepositoryIdentity(t *testing.T) {
	const prefix = "[package]\nversion = \"0.2.0\"\nflix = \"0.66.0\"\n"
	const repo = `repository = "github:acme/trail-map"`
	for _, tc := range []struct{ fields, name string }{
		{repo, "github:acme/trail-map"},
		{"name = \"local\"\n" + repo, "github:acme/trail-map"},
		{"name = 1\n" + repo, "github:acme/trail-map"},
		{`name = "legacy"`, "legacy"},
		{"", ""},
	} {
		result, err := Parse("flix.toml", []byte(prefix+tc.fields))
		if err != nil {
			t.Fatal(err)
		}
		if result.Name != tc.name || result.Version != "0.2.0" || len(result.Licenses) != 0 {
			t.Errorf("fields %q: unexpected package %+v, want name %q", tc.fields, result, tc.name)
		}
	}
}

func TestFlixPackagesLock(t *testing.T) {
	result := parseFixture(t, "testdata/flix/packages.lock", "packages.lock")
	if result.Ecosystem != "flix" || result.Kind != Supplement || result.Name != "" || result.Version != "" {
		t.Errorf("got %s %s %q %q", result.Ecosystem, result.Kind, result.Name, result.Version)
	}

	// Resolution inspected both versions of geo, but only downloaded one archive.
	want := map[string]struct{ purl, toml, fpkg string }{
		"github:acme/geo@1.3.1": {"pkg:github/acme/geo@1.3.1",
			"sha256:19b8e2bad69517b7b191fd22c7c8654ece0baec3d11afca3ec8f92164ae1bfad", ""},
		"github:acme/geo@1.3.2": {"pkg:github/acme/geo@1.3.2",
			"sha256:553a2d7f33a1aacc3add71a9cb8f851161ce2e938a38ae0ac2fb374175384300",
			"sha256:7ca51c65d13285abc28df3ae3cd6e03702c665b76d242e7879c3cb43842d5767"},
		"github:acme/map-tiles@0.4.1": {"pkg:github/acme/map-tiles@0.4.1",
			"sha256:a2bda9f5a13dd4ac507b6ec34d0e67b730454a16ee5119ea832b7fde18d7fcdf",
			"sha256:8e8c1da92630ef269b78ee51c8f6b811e4db471312124a589a5536ca54ed355c"},
	}
	if len(result.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(result.Dependencies), len(want), result.Dependencies)
	}
	for _, dep := range result.Dependencies {
		key := dep.Name + "@" + dep.Version
		w, ok := want[key]
		if !ok {
			t.Errorf("unexpected or duplicate dependency %q", key)
			continue
		}
		delete(want, key)
		if dep.Ecosystem != "github" || dep.PURL != w.purl || dep.Direct || dep.DirectKnown {
			t.Errorf("%s: unexpected package identity or directness: %+v", key, dep)
		}
		var artifacts []ArtifactIntegrity
		if w.fpkg != "" {
			artifacts = append(artifacts, flixArtifact("fpkg", w.fpkg))
		}
		artifacts = append(artifacts, flixArtifact("toml", w.toml))
		if !slices.Equal(dep.Artifacts, artifacts) {
			t.Errorf("%s Artifacts = %+v, want %+v", key, dep.Artifacts, artifacts)
		}
		if dep.Integrity != w.fpkg {
			t.Errorf("%s Integrity = %q, want only the archive digest if present", key, dep.Integrity)
		}
	}
}

func TestFlixEmptyPackagesLock(t *testing.T) {
	result, err := Parse("packages.lock", []byte("[lock]\nversion = 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 0 {
		t.Errorf("unexpected dependencies: %+v", result.Dependencies)
	}
}

func TestFlixPackagesLockIgnoresUnrecognizedIDs(t *testing.T) {
	result, err := Parse("packages.lock", []byte(`[lock]
version = 1
[packages."unknown:acme/old"."1.0.0"]
toml = "unrecognized"
[packages."github:acme/geo.js"."1.0.0"]
toml = "invalid"
[packages."github:acme/geo"."1.3.2"]
toml = "sha256:553a2d7f33a1aacc3add71a9cb8f851161ce2e938a38ae0ac2fb374175384300"
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "github:acme/geo" {
		t.Errorf("expected only the recognized package, got %+v", result.Dependencies)
	}
}

func TestFlixMalformed(t *testing.T) {
	const manifest = `[package]
version = "0.2.0"
flix = "0.65.0"
`
	const entry = `[lock]
version = 1
[packages."github:acme/geo"."1.3.2"]
`
	const digest = `"sha256:7ca51c65d13285abc28df3ae3cd6e03702c665b76d242e7879c3cb43842d5767"`
	for _, tc := range []struct{ file, input string }{
		{"flix.toml", "[package"},
		{"flix.toml", manifest + `repository = "github:missing-owner"`},
		{"flix.toml", "dependencies = 42\n" + manifest},
		{"flix.toml", "jar-dependencies = []\n" + manifest},
		{"flix.toml", manifest + "[dependencies]\n" + `"github:geo" = "1.3.2"`},
		{"flix.toml", manifest + "[dependencies]\n" + `"github:acme/geo" = { mount = "Geo" }`},
		{"flix.toml", manifest + "[mvn-dependencies]\n" + `"guava" = "33.4.8-jre"`},
		{"flix.toml", manifest + "[jar-dependencies]\n" + `"lib.jar" = "https://example.org/lib.jar"`},
		{"packages.lock", "[lock"},
		{"packages.lock", "[lock]"},
		{"packages.lock", "[lock]\nVersion = 1"},
		{"packages.lock", "[lock]\nversion = 1\nVersion = 2"},
		{"packages.lock", "packages = 1\n[lock]\nversion = 1"},
		{"packages.lock", "[lock]\nversion = 1\n[packages]\n" + `"github:acme/geo" = "1.3.2"`},
		{"packages.lock", entry + "TOML = " + digest},
		{"packages.lock", "[lock]\nversion = 2"},
		{"packages.lock", entry + "fpkg = " + digest},
		{"packages.lock", entry + `toml = "sha256:bad"`},
		{"packages.lock", entry + "toml = " + digest + "\n" + `fpkg = "sha256:bad"`},
	} {
		_, err := Parse(tc.file, []byte(tc.input))
		var parseErr *ParseError
		if !errors.As(err, &parseErr) || parseErr.Filename != tc.file {
			t.Errorf("Parse(%q, %q) error = %v, want ParseError for %s", tc.file, tc.input, err, tc.file)
		}
	}
}
