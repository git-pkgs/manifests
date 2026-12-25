package npm

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestPnpmShrinkwrap(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-shrinkwrap/shrinkwrap.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&pnpmLockParser{}).Parse("shrinkwrap.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	type entry struct {
		name, version string
		scope         core.Scope
		integrity     string
		registryURL   string
		source        core.Source
	}
	integrity := func(fill string, n int, prefix, suffix string) string {
		out := prefix
		for range n {
			out += fill
		}
		return out + suffix
	}
	sha512 := func(fill string) string { return integrity(fill, 86, "sha512-", "==") }
	sha1 := func(fill string) string { return integrity(fill, 27, "sha1-", "=") }
	want := []entry{
		{"@babel/core", "7.17.8", core.Runtime, sha512("A"), "", core.Source{}},
		{"@babel/helper-compilation-targets", "7.17.7", core.Runtime, sha512("B"), "", core.Source{}},
		{"acorn-jsx", "5.1.0", core.Runtime, sha512("C"), "", core.Source{}},
		{"acorn", "6.3.0", core.Runtime, sha1("D"), "", core.Source{}},
		{"eslint-config-standard-jsx", "6.0.2", core.Development, sha512("E"), "", core.Source{}},
		{"express", "4.16.4", core.Runtime, sha512("F"), "", core.Source{}},
		{"accepts", "1.3.5", core.Runtime, sha1("G"), "", core.Source{}},
		{"fsevents", "1.2.4", core.Runtime, sha512("H"), "", core.Source{}},
		// The github.com key after it must not leak its tarball here.
		{"internal-pkg", "1.0.0", core.Runtime, "", "https://npm.example.com/internal-pkg/-/internal-pkg-1.0.0.tgz", core.Source{}},
		// A codeload tarball is a download, not a registry.
		{"resolve", "1.8.1", core.Runtime, "", "", core.Source{Kind: core.SourceURL, Value: "https://codeload.github.com/zkochan/node-resolve/tar.gz/75108bc1d196f0cf770c3c7777f349cc4c3373b2"}},
	}
	var got []entry
	for _, d := range res.Dependencies {
		got = append(got, entry{d.Name, d.Version, d.Scope, d.Integrity, d.RegistryURL, d.Source})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParsePnpmPackageKeyPeerSuffix(t *testing.T) {
	for key, want := range map[string][2]string{
		"/acorn-jsx/5.1.0/acorn@6.3.0":                                       {"acorn-jsx", "5.1.0"},
		"/eslint-config-standard-jsx/6.0.2/e60ea4cf0c907bef2e3b23660a172e14": {"eslint-config-standard-jsx", "6.0.2"},
		"/@babel/helper-compilation-targets/7.17.7/@babel!core@7.17.8":       {"@babel/helper-compilation-targets", "7.17.7"},
		"/@babel/core/7.17.8":                                                {"@babel/core", "7.17.8"},
		"/react-dom@18.2.0(react@18.2.0)":                                    {"react-dom", "18.2.0"},
		"/@babel/core@7.0.0(@types/node@20.1.0)":                             {"@babel/core", "7.0.0"},
		"/foo/1.0.0_@types+node@20.1.0":                                      {"foo", "1.0.0"},
		"/@scope/bar/2.0.0_react@18.2.0":                                     {"@scope/bar", "2.0.0"},
		"repo@https://codeload.github.com/user/repo/tar.gz/abc":              {"repo", "https://codeload.github.com/user/repo/tar.gz/abc"},
		"foo@file:packages/foo":                                              {"foo", "file:packages/foo"},
		"@scope/repo@https://codeload.github.com/user/repo/tar.gz/abc":       {"@scope/repo", "https://codeload.github.com/user/repo/tar.gz/abc"},
	} {
		name, version := parsePnpmPackageKey(key)
		if [2]string{name, version} != want {
			t.Errorf("parsePnpmPackageKey(%q) = %q, %q, want %q", key, name, version, want)
		}
	}
}

func TestPnpmLockHostedPackage(t *testing.T) {
	content := []byte(`lockfileVersion: 5.4

packages:

  /left-pad/1.3.0:
    resolution: {integrity: sha512-left}
    dev: false

  github.com/user/repo/0123456789abcdef:
    resolution: {tarball: https://codeload.github.com/user/repo/tar.gz/0123456789abcdef}
    dependencies:
      name: 2.0.0
    dev: true
    name: repo
    version: 1.0.0

  github.com/user/unnamed/fedcba9876543210:
    resolution: {tarball: https://codeload.github.com/user/unnamed/tar.gz/fedcba9876543210}
    dev: false

  github.com/user/peer/abc(react@18.2.0):
    resolution: {tarball: https://codeload.github.com/user/peer/tar.gz/abc}
    name: '@scope/peer'
    version: 1.0.0

  github.com/user/legacy/abc_react@18.2.0:
    resolution: {tarball: https://codeload.github.com/user/legacy/tar.gz/abc}
    name: legacy
    version: 2.0.0

  file:vendor/foo-1.0.0.tgz:
    resolution: {integrity: sha512-local, tarball: file:vendor/foo-1.0.0.tgz}
    name: lodash
    version: 4.17.20

  file:foo@1.0.0.tgz:
    resolution: {integrity: sha512-local, tarball: file:foo@1.0.0.tgz}
    name: foo
    version: 1.0.0

  link:packages/bar:
    name: bar
    version: 0.0.0
`)
	res, err := (&pnpmLockParser{}).Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatal(err)
	}
	// Blocks without name and version and local file: or link: blocks are skipped.
	codeload := func(name, version string, scope core.Scope, url string) core.Dependency {
		dep := core.Dependency{Name: name, Version: version, Scope: scope, Source: core.Source{Kind: core.SourceURL, Value: url}}
		dep.PURL = npmQualifiedPURL(dep, "download_url", url)
		return dep
	}
	want := []core.Dependency{
		{Name: "left-pad", Version: "1.3.0", Scope: core.Runtime, Integrity: "sha512-left"},
		codeload("repo", "1.0.0", core.Development, "https://codeload.github.com/user/repo/tar.gz/0123456789abcdef"),
		codeload("@scope/peer", "1.0.0", core.Runtime, "https://codeload.github.com/user/peer/tar.gz/abc"),
		codeload("legacy", "2.0.0", core.Runtime, "https://codeload.github.com/user/legacy/tar.gz/abc"),
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}
