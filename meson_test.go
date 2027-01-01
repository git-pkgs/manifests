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
	versions := []string{">=1.2", "", "", ""}
	if len(r.Dependencies) != len(names) || len(r.Declarations) != len(names) {
		t.Fatalf("unexpected dependencies/declarations: %+v / %+v", r.Dependencies, r.Declarations)
	}
	for i, d := range r.Dependencies {
		if d.Name != names[i] || d.Version != versions[i] || d.Scope != scopes[i] || !d.DirectKnown || !d.Direct || !d.NoPURL || d.Ecosystem != "" || d.PURL != "" {
			t.Errorf("dependency %d: %+v", i, d)
		}
		dec := r.Declarations[i]
		if dec.Name != d.Name || dec.Version != d.Version || dec.Scope != d.Scope || !dec.Direct || !dec.NoPURL || dec.Ecosystem != "" || dec.PURL != "" || dec.Location == "" {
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
	names := []string{"prefer", "first", "second", "third", "nested", "after"}
	if len(r.Dependencies) != len(names) {
		t.Fatalf("dependencies: %+v", r.Dependencies)
	}
	for i, dep := range r.Dependencies {
		scope := Runtime
		if i == 4 {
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

func TestMesonReviewLocations(t *testing.T) {
	const body = `dependency('a/b')
dependency('a%2Fb', native: true)
dependency('a/b', version: '>=1')
`
	want := []string{"dependency/a%2Fb", "dependency/a%252Fb", "dependency/a%2Fb/2"}
	for _, prefix := range []string{"", "dependency('unrelated')\n"} {
		r, err := Parse("meson.build", []byte(prefix+body))
		if err != nil {
			t.Fatal(err)
		}
		offset := 0
		if prefix != "" {
			offset = 1
		}
		if len(r.Declarations) != len(want)+offset {
			t.Fatalf("declarations: %+v", r.Declarations)
		}
		for i, location := range want {
			if d := r.Declarations[i+offset]; d.Location != location || !d.NoPURL || !d.Direct {
				t.Errorf("declaration %d: %+v; want %s", i, d, location)
			}
		}
	}
}

func TestMesonReviewVersions(t *testing.T) {
	const src = `dependency('glib-2.0', version: '>=2.50')
dependency('sdl2', 'SDL2', version: ['>=2', '<3'], native: true)
dependency('mixed', version: ['>=2', get_option('v')])
dependency('dynamic', version: get_option('v'))
dependency('concat', version: '>=2' + suffix)
dependency('empty', version: [])
dependency('list-trailing', version: ['>=2', '<3',])
dependency('list-number', version: ['>=2', 3])
dependency('list-nested', version: ['>=2', ['<3']])
dependency('list-formatted', version: ['>=2', f'<@latest@'])
dependency('list-suffix', version: ['>=2'] + limits)
dependency('list-empty-member', version: ['>=2', ''])
dependency('list-malformed', version: ['>=2',, '<3'])
dependency(dynamic_name, 'static-alternative', version: '>=1')
dependency('first', dynamic_alternative, version: '>=1')
`
	wantNames := []string{"glib-2.0", "sdl2", "mixed", "dynamic", "concat", "empty", "list-trailing", "list-number", "list-nested", "list-formatted", "list-suffix", "list-empty-member", "list-malformed", "first"}
	wantVersions := []string{">=2.50", ">=2, <3", "", "", "", "", ">=2, <3", "", "", "", "", ">=2, ", "", ">=1"}
	r, err := Parse("meson.build", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Dependencies) != len(wantNames) || len(r.Declarations) != len(wantNames) {
		t.Fatalf("unexpected dependencies/declarations: %+v / %+v", r.Dependencies, r.Declarations)
	}
	for i, name := range wantNames {
		scope := Runtime
		if name == "sdl2" {
			scope = Build
		}
		d, dec := r.Dependencies[i], r.Declarations[i]
		if d.Name != name || d.Version != wantVersions[i] || d.Scope != scope || !d.NoPURL || !d.Direct || !d.DirectKnown || d.PURL != "" {
			t.Errorf("dependency %d: %+v", i, d)
		}
		if dec.Name != name || dec.Version != wantVersions[i] || dec.Scope != scope || !dec.NoPURL || !dec.Direct || dec.PURL != "" {
			t.Errorf("declaration %d: %+v", i, dec)
		}
	}
}
