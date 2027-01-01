package manifests

import (
	"os"
	"slices"
	"testing"
)

func TestMesonManifest(t *testing.T) {
	eco, kind, ok := Identify("src/meson.build")
	if !ok || eco != "meson" || kind != Manifest {
		t.Fatalf("Identify: %q, %s, %v", eco, kind, ok)
	}
	got, warnings := DiscoverManifests(NewFSReader(os.DirFS("testdata/meson")))
	if len(warnings) != 0 || !slices.Equal(got, []DiscoveredManifest{{Path: "meson.build", Ecosystem: "meson", Kind: Manifest}}) {
		t.Fatalf("DiscoverManifests: %v (%v)", got, warnings)
	}
	r := parseFixture(t, "testdata/meson/meson.build", "meson.build")
	if r.Ecosystem != "meson" || r.Kind != Manifest || r.Name != "render-demo" || r.Version != "1.2.0" || !slices.Equal(r.Licenses, []string{"MIT", "BSD-3-Clause"}) {
		t.Fatalf("metadata: %+v", r)
	}
	names := []string{"zlib", "crypto", "generator", "thread-lib"}
	scopes := []Scope{Runtime, Runtime, Build, Runtime}
	if len(r.Dependencies) != len(names) || len(r.Declarations) != len(names) {
		t.Fatalf("unexpected dependencies/declarations: %+v / %+v", r.Dependencies, r.Declarations)
	}
	for i, d := range r.Dependencies {
		if d.Name != names[i] || d.Scope != scopes[i] || !d.DirectKnown || !d.Direct || !d.NoPURL || d.Ecosystem != "" || d.PURL != "" {
			t.Errorf("dependency %d: %+v", i, d)
		}
		dec := r.Declarations[i]
		if dec.Name != d.Name || dec.Scope != d.Scope || !dec.Direct || !dec.NoPURL || dec.Ecosystem != "" || dec.PURL != "" || dec.Location == "" {
			t.Errorf("declaration %d: %+v", i, dec)
		}
	}
}

func TestMesonExpressions(t *testing.T) {
	const src = `project(get_option('name'), version: 'bad'.format(), license: 'MIT')
dependency(f'@computed@')
dependency('prefer', 'alternate')
dependency(dynamic_name, 'fallback')
dependency('prefix' + 'suffix')
dependency('not-a-literal'.format())
dependency('first', native: true and flag)
dependency('second', extra: {'native': true})
dependency('third', native: (false or true))
executable('main', dependencies: [dependency('nested', native: true)])
# dependency('in-comment')
msg = f'''multi-line
dependency('faked')
'''
dependency('after')
`
	r, err := Parse("meson.build", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "" || r.Version != "" || !slices.Equal(r.Licenses, []string{"MIT"}) {
		t.Errorf("metadata: %+v", r)
	}
	names := []string{"first", "second", "third", "nested", "after"}
	if len(r.Dependencies) != len(names) {
		t.Fatalf("dependencies: %+v", r.Dependencies)
	}
	for i, dep := range r.Dependencies {
		scope := Runtime
		if i == 3 {
			scope = Build
		}
		if dep.Name != names[i] || dep.Scope != scope {
			t.Errorf("dependency %d: %+v", i, dep)
		}
	}
}

func TestMesonContinuedLines(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n"} {
		src := "obj.\\  # continue method" + newline + "dependency('not-global')" + newline +
			"dependency('tool', native: \\\t # build machine" + newline + "true)" + newline +
			"dependency\\  " + newline + "('plain')"
		r, err := Parse("meson.build", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Dependencies) != 2 || r.Dependencies[0].Name != "tool" || r.Dependencies[0].Scope != Build || r.Dependencies[1].Name != "plain" || r.Dependencies[1].Scope != Runtime {
			t.Errorf("newline %q: got %+v", newline, r.Dependencies)
		}
	}
}
