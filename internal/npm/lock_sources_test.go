package npm

import (
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestNpmLockGitRepo(t *testing.T) {
	for location, want := range map[string]string{
		"git+ssh://git@github.com/owner/a.git":   "git+ssh://git@github.com/owner/a.git",
		"git://github.com/owner/a.git":           "git://github.com/owner/a.git",
		"ssh://git@github.com/owner/a.git":       "git+ssh://git@github.com/owner/a.git",
		"git@github.com:owner/a.git":             "git+ssh://git@github.com/owner/a.git",
		"git@gitlab.example.com:/group/a.git":    "git+ssh://git@gitlab.example.com/group/a.git",
		"https://github.com/owner/a.git":         "git+https://github.com/owner/a.git",
		"http://git.example.com/a.git":           "git+http://git.example.com/a.git",
		"https://registry.yarnpkg.com/a/-/a.tgz": "",
		"https://codeload.github.com/o/a/tar.gz": "",
		"npm:1.0.0":                              "",
		"@github.com:owner/a.git":                "",
		"file:../a":                              "",
		"":                                       "",
	} {
		got, ok := npmLockGitRepo(location)
		if got != want || ok != (want != "") {
			t.Errorf("npmLockGitRepo(%q) = %q, %v, want %q", location, got, ok, want)
		}
	}
}

func TestNpmLockCommitRepo(t *testing.T) {
	for location, want := range map[string]string{
		"https://git.example.com/group/proj":   "git+https://git.example.com/group/proj",
		"http://git.example.com/group/proj":    "git+http://git.example.com/group/proj",
		"https://github.com/owner/a.git":       "git+https://github.com/owner/a.git",
		"git@github.com:owner/a.git":           "git+ssh://git@github.com/owner/a.git",
		"git+ssh://git@github.com/owner/a.git": "git+ssh://git@github.com/owner/a.git",
		"file:../a":                            "",
		"":                                     "",
	} {
		got, ok := npmLockCommitRepo(location)
		if got != want || ok != (want != "") {
			t.Errorf("npmLockCommitRepo(%q) = %q, %v, want %q", location, got, ok, want)
		}
	}
}

// A yarn v1 resolved fragment can be a tarball sha1, so a bare URL stays a tarball there.
func TestYarnResolvedBareURL(t *testing.T) {
	if got := yarnResolved("https://git.example.com/group/proj#abc"); got != "https://git.example.com/group/proj" {
		t.Errorf("yarnResolved = %q", got)
	}
}

func TestYarnResolved(t *testing.T) {
	for resolved, want := range map[string]string{
		"https://registry.yarnpkg.com/a/-/a-1.0.0.tgz#89abcdef": "https://registry.yarnpkg.com/a/-/a-1.0.0.tgz",
		"https://registry.yarnpkg.com/a/-/a-1.0.0.tgz":          "https://registry.yarnpkg.com/a/-/a-1.0.0.tgz",
		"https://github.com/owner/a.git#abc123":                 "git+https://github.com/owner/a.git#abc123",
		"git+ssh://git@github.com/owner/a.git#abc123":           "git+ssh://git@github.com/owner/a.git#abc123",
		"git+ssh://git@github.com/owner/a.git":                  "git+ssh://git@github.com/owner/a.git",
	} {
		if got := yarnResolved(resolved); got != want {
			t.Errorf("yarnResolved(%q) = %q, want %q", resolved, got, want)
		}
	}
}

func TestYarnBerryResolved(t *testing.T) {
	for resolution, want := range map[string]string{
		"a@https://github.com/owner/a.git#commit=abc":                "git+https://github.com/owner/a.git#abc",
		"@scope/a@git+ssh://git@github.com/owner/a.git#commit=abc":   "git+ssh://git@github.com/owner/a.git#abc",
		"a@https://github.com/owner/mono.git#workspace=a&commit=abc": "git+https://github.com/owner/mono.git#abc",
		"a@https://npm.example.com/a/-/a-1.0.0.tgz":                  "https://npm.example.com/a/-/a-1.0.0.tgz",
		"a@npm:1.0.0":            "",
		"a@workspace:packages/a": "",
		"fsevents@patch:fsevents@npm%3A2.3.2#optional!builtin<compat>": "",
		"a@https://github.com/owner/a.git#head=main":                   "",
		"a@https://git.example.com/group/proj#commit=abc":              "git+https://git.example.com/group/proj#abc",
		"a@https://npm.example.com/a/-/a-1.0.0.tgz#commit=abc":         "git+https://npm.example.com/a/-/a-1.0.0.tgz#abc",
		"": "",
	} {
		if got := yarnBerryResolved(resolution); got != want {
			t.Errorf("yarnBerryResolved(%q) = %q, want %q", resolution, got, want)
		}
	}
}

func TestIsPnpmLocalKey(t *testing.T) {
	for key, want := range map[string]bool{
		"file:vendor/foo-1.0.0.tgz":                   true,
		"link:packages/bar":                           true,
		"foo@file:packages/foo":                       true,
		"bar@file:vendor/bar-1.0.0.tgz":               true,
		"@scope/baz@link:packages/baz":                true,
		"/foo@file:packages/foo(react@18.2.0)":        true,
		"foo@1.0.0":                                   false,
		"@scope/foo@1.0.0":                            false,
		"/foo/1.0.0":                                  false,
		"a@git+ssh://git@github.com/owner/a.git#abc":  false,
		"b@https://codeload.github.com/o/b/tar.gz/ab": false,
	} {
		if got := isPnpmLocalKey(key); got != want {
			t.Errorf("isPnpmLocalKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestPnpmVersionField(t *testing.T) {
	content := []byte(`lockfileVersion: '9.0'

packages:

  d@1.0.0:
    resolution: {integrity: sha512-ddd}
    version: 9.9.9

  g@git+ssh://git@github.com/owner/g.git#abc:
    resolution: {commit: abc, repo: git@github.com:owner/g.git, type: git}
    version: 2.0.0
`)
	res, err := (&pnpmLockParser{}).Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatal(err)
	}
	// The version field replaces the key's version only for a URL key.
	if len(res.Dependencies) != 2 || res.Dependencies[0].Version != "1.0.0" || res.Dependencies[1].Version != "2.0.0" {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestPnpmGitResolutionOnlyFromResolution(t *testing.T) {
	content := []byte(`lockfileVersion: '6.0'

packages:

  /uses-repo@1.0.0:
    resolution: {integrity: sha512-aaa}
    dependencies:
      commit: 2.0.0
      repo: 3.0.0
    dev: false

  github.com/owner/block/abc:
    name: block
    version: 0.1.0
    resolution:
      commit: abc
      repo: git@github.com:owner/block.git
      type: git
    dependencies:
      repo: 3.0.0
    dev: true
`)
	res, err := (&pnpmLockParser{}).Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatal(err)
	}
	block := core.Dependency{Name: "block", Version: "0.1.0", Scope: core.Development,
		Source: core.Source{Kind: core.SourceGit, Value: "git+ssh://git@github.com/owner/block.git", Ref: "abc"}}
	block.PURL = npmGitPURL(block)
	want := []core.Dependency{
		{Name: "uses-repo", Version: "1.0.0", Scope: core.Runtime, Integrity: "sha512-aaa"},
		block,
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies =\n%+v\nwant\n%+v", res.Dependencies, want)
	}
}
