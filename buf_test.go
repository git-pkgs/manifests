package manifests

import (
	"errors"
	"os"
	"testing"
)

func TestBufModules(t *testing.T) {
	const commit = "9247f4104d234e2fa5f28ed89a1ee738"
	const hash = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	type module struct{ name, ref, digest string }
	for _, tc := range []struct {
		file    string
		kind    Kind
		modules []module
	}{
		{"v1/buf.yaml", Manifest, []module{{"buf.build/atelier/types", "", ""}, {"proto.example.org:8443/ledger/money", "stable", ""}}},
		{"v2/buf.yaml", Manifest, []module{{"buf.build/atelier/types", "", ""}, {"buf.build/atelier/money", commit, ""}}},
		{"v1/buf.lock", Lockfile, []module{{"proto.example.org:8443/ledger/money", commit, "shake256:" + hash}}},
		{"v2/buf.lock", Lockfile, []module{{"buf.build/atelier/money", commit, "b5:" + hash}}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			path := "testdata/buf/" + tc.file
			eco, kind, ok := Identify(path)
			if !ok || eco != "buf" || kind != tc.kind {
				t.Fatalf("Identify = (%q, %q, %v)", eco, kind, ok)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			r, err := Parse(path, b)
			if err != nil {
				t.Fatal(err)
			}
			if r.Kind != tc.kind || r.Ecosystem != "buf" || len(r.Dependencies) != len(tc.modules) {
				t.Fatalf("Parse = %+v", r)
			}
			for i, want := range tc.modules {
				d := r.Dependencies[i]
				if d.Name != want.name || d.Version != want.ref || d.Integrity != want.digest {
					t.Errorf("module %d: %+v; want %+v", i, d, want)
				}
				if d.Ecosystem != "buf" || d.PURL != "" || d.NoPURL || d.Source != (Source{}) || d.Direct != (tc.kind == Manifest) || d.Scope != Build {
					t.Errorf("module %d: unexpected dependency metadata: %+v", i, d)
				}
			}
		})
	}
}

func TestBufEmptyAndMalformed(t *testing.T) {
	const legacyDeps = "deps: [{remote: buf.build, owner: acme, repository: types, commit: 9247f4104d234e2fa5f28ed89a1ee738}]\n"
	for _, tc := range []struct {
		file, input string
		count       int
		invalid     bool
	}{
		{"buf.yaml", "version: v2\nmodules: [{path: proto}]\n", 0, false},
		{"buf.lock", "version: v1\ndeps: []\n", 0, false},
		{"buf.yaml", "version: v1beta1\ndeps: [buf.build/a/b]\n", 1, false},
		{"buf.lock", "version: v1beta1\n" + legacyDeps, 1, false},
		{"buf.lock", legacyDeps, 1, false},
		{"buf.lock", "version: v3\ndeps: []", 0, true},
		{"buf.yaml", "deps: [buf.build/a/b]\n", 0, true},
		{"buf.yaml", "version: v2\ndeps: [./proto, ../foo/bar, '', {}, 17, a/b/c/d, 'buf.build/a/b:', 'buf.build/a/b:x:y', buf.build/acme/ok]\n", 1, false},
		{"buf.lock", "version: v2\ndeps: [{name: buf.build/a/b}, null, {name: nonsense, commit: abc}, {name: buf.build/acme/ok, commit: 9247f4104d234e2fa5f28ed89a1ee738}]\n", 1, false},
		{"buf.lock", "version: v1\ndeps: [{remote: '', owner: acme, repository: types, commit: abc}]\n", 0, false},
		{"buf.yaml", "version: v2\ndeps: [", 0, true},
		{"buf.yaml", "version: v3\ndeps: []", 0, true},
	} {
		r, err := Parse(tc.file, []byte(tc.input))
		if tc.invalid {
			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Errorf("%q: expected ParseError; got %v", tc.input, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.input, err)
			continue
		}
		if len(r.Dependencies) != tc.count {
			t.Errorf("%q: got %+v", tc.input, r.Dependencies)
		}
	}
}
