package manifests

import (
	"errors"
	"os"
	"testing"
)

func parseJsonnetFixture(t *testing.T, file string, kind Kind) *ParseResult {
	t.Helper()
	path := "testdata/jsonnet/" + file
	eco, got, ok := Identify(path)
	if !ok || eco != "jsonnet" || got != kind {
		t.Fatalf("Identify(%q) = %q, %q, %v", path, eco, got, ok)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Parse(path, data)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestJsonnetManifest(t *testing.T) {
	r := parseJsonnetFixture(t, "jsonnetfile.json", Manifest)
	if len(r.Dependencies) != 3 || len(r.Declarations) != 3 {
		t.Fatalf("got %+v", r)
	}
	for i, want := range []struct {
		name, version, purl string
		source              Source
	}{
		{"git.example.org/ops/mixins/lib/dashboards", "v2.0.0", "pkg:git/git.example.org/ops/mixins#lib/dashboards",
			Source{Kind: SourceGit, Value: "https://git.example.org/ops/mixins.git", Ref: "v2.0.0", Rel: "lib/dashboards"}},
		{"git.example.org/ops/mixins/lib/alerts", "main", "pkg:git/git.example.org/ops/mixins#lib/alerts",
			Source{Kind: SourceGit, Value: "git@git.example.org:ops/mixins.git", Ref: "main", Rel: "lib/alerts"}},
		{"../shared", "", "", Source{Kind: SourcePath, Value: "../shared"}},
	} {
		d := r.Dependencies[i]
		if d.Name != want.name || d.Version != want.version || d.PURL != want.purl || d.Source != want.source ||
			!d.Direct || !d.DirectKnown || d.Scope != Runtime || d.RegistryURL != "" {
			t.Errorf("dependency %d = %+v", i, d)
		}
		decl := r.Declarations[i]
		if decl.Name != d.Name || decl.Version != d.Version || decl.PURL != d.PURL || decl.Source != d.Source || !decl.Direct {
			t.Errorf("declaration %d = %+v", i, decl)
		}
	}
}

func TestJsonnetLockfile(t *testing.T) {
	r := parseJsonnetFixture(t, "jsonnetfile.lock.json", Lockfile)
	if len(r.Dependencies) != 2 || len(r.Declarations) != 0 {
		t.Fatalf("got %+v", r)
	}
	for i, want := range []struct{ repo, subdir, commit, sum string }{
		{"git.example.org/ops/mixins", "#lib/dashboards", "0123456789abcdef0123456789abcdef01234567", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		{"git.example.org/ops/base", "", "fedcba9876543210fedcba9876543210fedcba98", ""},
	} {
		d := r.Dependencies[i]
		if d.Version != want.commit || d.Integrity != want.sum || d.Source.Ref != want.commit ||
			d.PURL != "pkg:git/"+want.repo+"@"+want.commit+want.subdir || d.Ecosystem != "git" || d.Direct || d.DirectKnown {
			t.Errorf("pin %d = %+v", i, d)
		}
	}
}

func TestJsonnetMixedEntries(t *testing.T) {
	const input = `{"dependencies":[
		{"name":"legacy","source":{"git":{"remote":"https://reader@example.org/team/lib.git"}},"version":"edge"},
		{"source":{"git":{"remote":"https://example.org/team/lib.git","subdir":"../outside"}}},
		{"source":{"local":{"directory":"./local"}}},
		null, 42, {"source":{"git":{"remote":"file:///tmp/project"}}},
		{"source":{"git":{"remote":"https://example.org/team/lib.git","subdir":"/sub/"}},"version":"0123456789abcdef0123456789abcdef01234567"}
	]}`
	r, err := Parse("jsonnetfile.json", []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Dependencies) != 3 || len(r.Declarations) != 3 ||
		r.Dependencies[0].Name != "example.org/team/lib" || r.Dependencies[0].Source.Value != "https://example.org/team/lib.git" ||
		r.Declarations[2].Location != "dependencies/6" {
		t.Fatalf("got %+v", r)
	}
	lock, err := Parse("jsonnetfile.lock.json", []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(lock.Dependencies) != 1 || lock.Dependencies[0].Name != "example.org/team/lib/sub" ||
		lock.Dependencies[0].Source.Rel != "sub" {
		t.Fatalf("got %+v", lock.Dependencies)
	}
}

func TestJsonnetShorthandRemote(t *testing.T) {
	const input = `{"dependencies":[
		{"source":{"git":{"remote":"../git.example.org/team/lib"}}},
		{"source":{"git":{"remote":"vendor/team/lib"}}},
		{"source":{"git":{"remote":"file:/srv/git/local.git"}}},
		{"source":{"git":{"remote":"git.example.org/team"}}},
		{"source":{"git":{"remote":"git.example.org/team/lib.git","subdir":"dashboards"}},"version":"0123456789abcdef0123456789abcdef01234567"}
	]}`
	for _, file := range []string{"jsonnetfile.json", "jsonnetfile.lock.json"} {
		r, err := Parse(file, []byte(input))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Dependencies) != 1 || r.Dependencies[0].Name != "git.example.org/team/lib/dashboards" ||
			r.Dependencies[0].Source.Value != "git.example.org/team/lib.git" {
			t.Errorf("%s: got %+v", file, r.Dependencies)
		}
	}
}

func TestJsonnetInvalidDocument(t *testing.T) {
	for _, input := range []string{`{`, `{"dependencies":{}}`, `{"version":2,"dependencies":[]}`} {
		_, err := Parse("jsonnetfile.json", []byte(input))
		var parseErr *ParseError
		if !errors.As(err, &parseErr) || parseErr.Filename != "jsonnetfile.json" {
			t.Errorf("Parse(%q): got %v, want ParseError", input, err)
		}
	}
}
