package clojure

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parseDepsFixture(t *testing.T, name string) *core.Result {
	t.Helper()
	content, err := os.ReadFile("../../testdata/clojure/" + name)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&depsEDNParser{}).Parse(name, content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return res
}

func TestDepsEDN(t *testing.T) {
	res := parseDepsFixture(t, "deps.edn")

	dep := func(name, version string, scope core.Scope, source core.Source) core.Dependency {
		return core.Dependency{Name: name, Version: version, Scope: scope, Direct: true, Source: source}
	}
	git := func(url, tag, sha, root string) core.Source {
		return core.Source{Kind: core.SourceGit, Value: url, Tag: tag, Ref: sha, Rel: root}
	}
	want := []core.Dependency{
		dep("org.clojure/clojure", "1.11.1", core.Runtime, core.Source{}),
		dep("ring/ring-core", "1.10.0", core.Runtime, core.Source{}),
		dep("cheshire", "5.12.0", core.Runtime, core.Source{}),
		dep("org.lwjgl/lwjgl", "3.3.3", core.Runtime, core.Source{}),
		dep("io.github.clojure/tools.build", "", core.Runtime, git("https://github.com/clojure/tools.build.git", "v0.9.6", "8e78bcc", "")),
		dep("com.example/forked", "", core.Runtime, git("https://git.example.com/forked.git", "", "0123456789abcdef0123456789abcdef01234567", "lib")),
		dep("legacy/gitdep", "", core.Runtime, git("https://github.com/legacy/gitdep.git", "", "abc123", "")),
		dep("my/local-lib", "", core.Runtime, core.Source{Kind: core.SourcePath, Value: "../local-lib"}),
		dep("lambdaisland/kaocha", "1.87.1366", core.Test, core.Source{}),
		dep("io.github.cognitect-labs/test-runner", "", core.Test, git("https://github.com/cognitect-labs/test-runner.git", "v0.5.1", "dfb30dd", "")),
		dep("nrepl/nrepl", "1.1.0", core.Development, core.Source{}),
		dep("io.github.clojure/tools.build", "0.9.6", core.Build, core.Source{}),
		dep("com.github.liquidz/antq", "2.8.1185", core.Development, core.Source{}),
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	if len(res.Declarations) != len(want) {
		t.Fatalf("declarations = %+v", res.Declarations)
	}
	wantLocations := map[int]string{
		0:  "deps/org.clojure/clojure",
		3:  "deps/org.lwjgl/lwjgl$natives-linux",
		8:  "aliases/test/extra-deps/lambdaisland/kaocha",
		11: "aliases/build/deps/io.github.clojure/tools.build",
		12: "aliases/outdated/replace-deps/com.github.liquidz/antq",
	}
	for index, location := range wantLocations {
		if got := res.Declarations[index].Location; got != location {
			t.Errorf("declaration %d location = %q, want %q", index, got, location)
		}
	}
}

func TestBBEDN(t *testing.T) {
	res := parseDepsFixture(t, "bb.edn")
	want := []core.Dependency{
		{Name: "medley/medley", Version: "1.4.0", Scope: core.Runtime, Direct: true},
		{
			Name: "io.github.babashka/fs", Scope: core.Runtime, Direct: true,
			Source: core.Source{Kind: core.SourceGit, Value: "https://github.com/babashka/fs.git", Ref: "a8d22b3"},
		},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestDepsEDNEdgeCases(t *testing.T) {
	content := `{:deps {"string/lib" {:mvn/version "1"}
        not-a-map "1.0"
        unknown.host/repo {:git/sha "abc"}
        ok/lib {:mvn/version "2.0"}}
 :aliases {"string-alias" {:extra-deps {skipped/lib {:mvn/version "1"}}}
           :empty {}
           :test/unit {:extra-deps {unit/lib {:mvn/version "3"}}}}}`
	res, err := (&depsEDNParser{}).Parse("deps.edn", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{
		{Name: "unknown.host/repo", Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGit, Ref: "abc"}},
		{Name: "ok/lib", Version: "2.0", Scope: core.Runtime, Direct: true},
		{Name: "unit/lib", Version: "3", Scope: core.Test, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestDepsEDNNamespacedMaps(t *testing.T) {
	content := `{:deps {org.clojure/clojure #:mvn{:version "1.11.1"}
        foo/bar #:git{:url "https://x/y.git" :sha "abc" :tag "v1"}
        io.github.a/b #:git {:sha "def"}}
 :x ##Inf :y ##NaN}`
	res, err := (&depsEDNParser{}).Parse("deps.edn", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{
		{Name: "org.clojure/clojure", Version: "1.11.1", Scope: core.Runtime, Direct: true},
		{Name: "foo/bar", Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGit, Value: "https://x/y.git", Tag: "v1", Ref: "abc"}},
		{Name: "io.github.a/b", Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGit, Value: "https://github.com/a/b.git", Ref: "def"}},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestDepsEDNInvalid(t *testing.T) {
	for _, content := range []string{"[:not :a :map]", "{:deps {a/b", ""} {
		if _, err := (&depsEDNParser{}).Parse("deps.edn", []byte(content)); err == nil {
			t.Errorf("expected a parse error for %q", content)
		}
	}
}

func TestAliasScope(t *testing.T) {
	for alias, want := range map[string]core.Scope{
		"test":        core.Test,
		"test/unit":   core.Test,
		"kaocha-test": core.Test,
		"build":       core.Build,
		"build/jar":   core.Build,
		"dev":         core.Development,
		"rebuild":     core.Development,
	} {
		if got := aliasScope(alias); got != want {
			t.Errorf("aliasScope(%q) = %q, want %q", alias, got, want)
		}
	}
}

func TestInferGitURL(t *testing.T) {
	for lib, want := range map[string]string{
		"io.github.user/repo":   "https://github.com/user/repo.git",
		"com.github.user/repo":  "https://github.com/user/repo.git",
		"io.gitlab.group/proj":  "https://gitlab.com/group/proj.git",
		"org.bitbucket.team/x":  "https://bitbucket.org/team/x.git",
		"org.codeberg.user/x":   "https://codeberg.org/user/x.git",
		"page.codeberg.user/x":  "https://codeberg.org/user/x.git",
		"ht.sr.user/repo":       "https://git.sr.ht/~user/repo",
		"io.github/repo":        "",
		"unqualified":           "",
		"org.example.user/repo": "",
	} {
		if got := inferGitURL(lib); got != want {
			t.Errorf("inferGitURL(%q) = %q, want %q", lib, got, want)
		}
	}
}
