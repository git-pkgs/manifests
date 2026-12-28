package manifests

import (
	"errors"
	"os"
	"slices"
	"testing"
)

func TestFPMDiscovery(t *testing.T) {
	eco, kind, ok := Identify("src/fpm.toml")
	if !ok || eco != "fpm" || kind != Manifest {
		t.Fatalf("Identify = %q, %q, %v", eco, kind, ok)
	}
	files, warnings := DiscoverManifests(NewFSReader(os.DirFS("testdata/fpm")))
	want := []DiscoveredManifest{{Path: "fpm.toml", Ecosystem: "fpm", Kind: Manifest}}
	if len(warnings) != 0 || !slices.Equal(files, want) {
		t.Errorf("discovered %+v, warnings %v", files, warnings)
	}
}

func TestFPMManifest(t *testing.T) {
	got := parseFixture(t, "testdata/fpm/fpm.toml", "fpm.toml")
	if got.Ecosystem != "fpm" || got.Kind != Manifest || got.Name != "weather" || got.Version != "0.3.0" || !slices.Equal(got.Licenses, []string{"MIT"}) {
		t.Fatalf("unexpected package metadata: %+v", got)
	}
	want := []struct {
		location, name, version string
		scope                   Scope
		source                  Source
	}{
		{"dependencies/grid", "grid", "1.4.2", Runtime, Source{Kind: SourceRegistry, Value: "science"}},
		{"dependencies/io", "io", "", Runtime, Source{Kind: SourcePath, Value: "../io"}},
		{"dependencies/openmp", "openmp", "*", Runtime, Source{}},
		{"dependencies/units", "units", "", Runtime, Source{Kind: SourceGit, Value: "https://example.org/units.git", Tag: "v1.0.0"}},
		{"dev-dependencies/test-drive", "test-drive", "", Development, Source{Kind: SourceGit, Value: "https://example.org/test-drive.git", Ref: "b79aa45"}},
		{"executable/0/dependencies/cli", "cli", "", Runtime, Source{Kind: SourceGit, Value: "https://example.org/cli", Branch: "main"}},
		{"example/0/dependencies/plotter", "plotter", "", Development, Source{Kind: SourceRegistry, Value: "graphics"}},
		{"test/0/dependencies/io", "io", "", Test, Source{Kind: SourcePath, Value: "test/io"}},
	}
	if len(got.Dependencies) != len(want) || len(got.Declarations) != len(want) {
		t.Fatalf("got %d dependencies and %d declarations, want %d each", len(got.Dependencies), len(got.Declarations), len(want))
	}
	for i, w := range want {
		d, decl := got.Dependencies[i], got.Declarations[i]
		if d.Name != w.name || d.Version != w.version || d.Scope != w.scope || d.Source != w.source || !d.Direct || !d.DirectKnown || d.PURL != "" || d.Ecosystem != "fpm" {
			t.Errorf("dependency %d = %+v, want %+v", i, d, w)
		}
		if decl.Location != w.location || decl.Name != w.name || decl.Version != w.version || decl.Scope != w.scope || decl.Source != w.source || !decl.Direct || decl.PURL != "" {
			t.Errorf("declaration %d = %+v, want %+v", i, decl, w)
		}
	}
}

func TestFPMInvalidTOML(t *testing.T) {
	_, err := Parse("fpm.toml", []byte("[dependencies"))
	var parseErr *ParseError
	if !errors.As(err, &parseErr) || parseErr.Filename != "fpm.toml" {
		t.Errorf("want a parse error for fpm.toml, got %v", err)
	}
}

func TestFPMTargetDependencies(t *testing.T) {
	got, err := Parse("fpm.toml", []byte(`
name = "apps"
[build]
link = ["m"]
[[executable]]
name = "one"
[executable.dependencies.lib]
git = "https://example.org/lib"
features = ["parallel", "fast"]
[[executable]]
name = "two"
[executable.dependencies]
lib = { path = "local", features = "serial" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dependencies) != 2 || len(got.Declarations) != 2 || got.Declarations[1].Location != "executable/1/dependencies/lib" {
		t.Fatalf("target dependencies: %+v", got.Declarations)
	}
	if !slices.Equal(got.Declarations[1].Extras, []string{"serial"}) {
		t.Errorf("local features = %v", got.Declarations[1].Extras)
	}
	want := []string{"parallel", "fast"}
	if !slices.Equal(got.Dependencies[0].Extras, want) || !slices.Equal(got.Declarations[0].Extras, want) {
		t.Errorf("dependency features = %v, declaration features = %v", got.Dependencies[0].Extras, got.Declarations[0].Extras)
	}
}

func TestFPMConditionalDependencies(t *testing.T) {
	got, err := Parse("fpm.toml", []byte(`
name = "demo"
[features]
threads.dependencies.openmp = "*"
fast.linux.dependencies.math = { path = "fastmath" }
fast.linux.flags = "-O3"
demos.example = [{ name = "demo", dependencies.plot = { git = "https://example.org/plot" } }]
extra.test = [{ name = "t", dependencies.test-drive = { git = "https://example.org/td" } }]
extra.executable = [{ name = "e", dependencies.cli = { path = "cli" } }]
[[features.fast.linux.test]]
name = "first"
[[features.fast.linux.test]]
name = "second"
[features.fast.linux.test.dependencies]
mpi = "*"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		location, marker string
		scope            Scope
	}{
		{"features/demos/example/0/dependencies/plot", "features.demos", Development},
		{"features/extra/executable/0/dependencies/cli", "features.extra", Optional},
		{"features/extra/test/0/dependencies/test-drive", "features.extra", Test},
		{"features/fast/linux/dependencies/math", "features.fast.linux", Optional},
		{"features/fast/linux/test/1/dependencies/mpi", "features.fast.linux", Test},
		{"features/threads/dependencies/openmp", "features.threads", Optional},
	}
	if len(got.Dependencies) != len(want) || len(got.Declarations) != len(want) {
		t.Fatalf("conditional dependencies: %+v", got.Dependencies)
	}
	for i, w := range want {
		d, decl := got.Dependencies[i], got.Declarations[i]
		if d.Scope != w.scope || decl.Scope != w.scope || d.Marker != w.marker || decl.Marker != w.marker || decl.Location != w.location {
			t.Errorf("got %+v and %+v, want %+v", d, decl, w)
		}
	}
}

func TestFPMVersionFile(t *testing.T) {
	got, err := Parse("fpm.toml", []byte(`version = "VERSION"`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "" {
		t.Errorf("got version %q from a filename", got.Version)
	}
}
