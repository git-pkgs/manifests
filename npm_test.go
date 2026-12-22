package manifests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestIdentify(t *testing.T) {
	tests := []struct {
		filename  string
		ecosystem string
		kind      Kind
		ok        bool
	}{
		{"package.json", "npm", Manifest, true},
		{"package-lock.json", "npm", Lockfile, true},
		{"npm-shrinkwrap.json", "npm", Lockfile, true},
		{"unknown.txt", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			eco, kind, ok := Identify(tt.filename)
			if ok != tt.ok {
				t.Errorf("ok = %v, want %v", ok, tt.ok)
			}
			if eco != tt.ecosystem {
				t.Errorf("ecosystem = %q, want %q", eco, tt.ecosystem)
			}
			if kind != tt.kind {
				t.Errorf("kind = %q, want %q", kind, tt.kind)
			}
		})
	}
}

func TestPURLGeneration(t *testing.T) {
	content, err := os.ReadFile("testdata/npm/package.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	result, err := Parse("package.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	deps := make(map[string]Dependency)
	for _, d := range result.Dependencies {
		deps[d.Name] = d
	}

	// Check PURL generation (no version for manifests)
	if babel, ok := deps["babel"]; ok {
		if babel.PURL != "pkg:npm/babel" {
			t.Errorf("babel PURL = %q, want %q", babel.PURL, "pkg:npm/babel")
		}
	}

	// Check PURL for scoped package (@ is URL-encoded in PURL)
	if actual, ok := deps["@some-scope/actual-package"]; ok {
		if actual.PURL != "pkg:npm/%40some-scope/actual-package" {
			t.Errorf("alias PURL = %q, want %q", actual.PURL, "pkg:npm/%40some-scope/actual-package")
		}
	}

	// Check lockfile PURL includes version
	lockContent, err := os.ReadFile("testdata/npm/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	lockResult, err := Parse("package-lock.json", lockContent)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	for _, d := range lockResult.Dependencies {
		if d.Name == "express" {
			if d.PURL != "pkg:npm/express@4.15.3" {
				t.Errorf("express PURL = %q, want %q", d.PURL, "pkg:npm/express@4.15.3")
			}
			break
		}
	}
}

func TestNPMPublishConfigProvenance(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
		want     *bool
	}{
		{name: "enabled", content: `{"publishConfig":{"provenance":true}}`, want: boolPointer(true)},
		{name: "disabled", content: `{"publishConfig":{"provenance":false}}`, want: boolPointer(false)},
		{name: "string", content: `{"name":"example","publishConfig":{"provenance":"true"}}`, wantName: "example"},
		{name: "null", content: `{"publishConfig":{"provenance":null}}`},
		{name: "other publish config shape", content: `{"name":"example","publishConfig":"public"}`, wantName: "example"},
		{name: "absent", content: `{}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Parse("package.json", []byte(test.content))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.Publication.Provenance, test.want) {
				t.Fatalf("provenance = %v, want %v", result.Publication.Provenance, test.want)
			}
			if result.Name != test.wantName {
				t.Fatalf("name = %q, want %q", result.Name, test.wantName)
			}
		})
	}
}

func TestNPMRCProvenance(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    *bool
	}{
		{name: "enabled", content: "registry=https://registry.npmjs.org\nprovenance=true\n", want: boolPointer(true)},
		{name: "quoted", content: "provenance=\"true\"\n", want: boolPointer(true)},
		{name: "inline hash comment", content: "provenance=true # publishing setting\n", want: boolPointer(true)},
		{name: "disabled", content: "provenance=false\n", want: boolPointer(false)},
		{name: "single quoted disabled", content: "provenance='false'\n", want: boolPointer(false)},
		{name: "inline semicolon comment", content: "provenance=false ; publishing setting\n", want: boolPointer(false)},
		{name: "dynamic", content: "provenance=${PROVENANCE}\n"},
		{name: "dynamic overrides literal", content: "provenance=true\nprovenance=${PROVENANCE}\n"},
		{name: "absent", content: "registry=https://registry.npmjs.org\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Parse(".npmrc", []byte(test.content))
			if err != nil {
				t.Fatal(err)
			}
			if result.Kind != Config {
				t.Fatalf("kind = %q, want %q", result.Kind, Config)
			}
			if !reflect.DeepEqual(result.Publication.Provenance, test.want) {
				t.Fatalf("provenance = %v, want %v", result.Publication.Provenance, test.want)
			}
		})
	}
}

func boolPointer(value bool) *bool {
	return &value
}

func TestNPMLockfileNestedDependencies(t *testing.T) {
	const content = `{"lockfileVersion":1,"dependencies":{
		"parent":{"version":"1.0.0","dev":true,"dependencies":{
			"shared":{"version":"2.0.0","optional":true,"dependencies":{
				"@scope/leaf":{"version":"3.0.0","dev":true,"optional":true,"integrity":"sha512-leaf"}
			}}
		}},
		"shared":{"version":"4.0.0"}
	}}`
	result, err := Parse("package-lock.json", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []Dependency{
		{Name: "@scope/leaf", Version: "3.0.0", Scope: Development, Integrity: "sha512-leaf", PURL: "pkg:npm/%40scope/leaf@3.0.0", Ecosystem: "npm"},
		{Name: "parent", Version: "1.0.0", Scope: Development, PURL: "pkg:npm/parent@1.0.0", Ecosystem: "npm"},
		{Name: "shared", Version: "2.0.0", Scope: Optional, PURL: "pkg:npm/shared@2.0.0", Ecosystem: "npm"},
		{Name: "shared", Version: "4.0.0", Scope: Runtime, PURL: "pkg:npm/shared@4.0.0", Ecosystem: "npm"},
	}
	sort.Slice(result.Dependencies, func(i, j int) bool {
		a, b := result.Dependencies[i], result.Dependencies[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Version < b.Version
	})
	if !reflect.DeepEqual(result.Dependencies, want) {
		t.Fatalf("got %+v, want %+v", result.Dependencies, want)
	}
}

func TestNPMLockfileLineIteration(t *testing.T) {
	const content = `{
  "lockfileVersion": 3,
  "packages": {
    "": {
      "dependencies": {"direct": "^1.0.0"}
    },
    "node_modules/direct": {
      "version": "1.0.0",
      "integrity": "LONG_INTEGRITY"
    },
    "node_modules/direct/node_modules/@scope/nested": {
      "version": "2.0.0",
      "devOptional": true
    },
    "node_modules/last": {
      "version": "3.0.0",
      "optional": true
    }
  }
}`
	integrity := strings.Repeat("x", 128<<10)
	for _, version := range []int{2, 3} {
		for _, newline := range []string{"\n", "\r\n"} {
			for _, trailing := range []bool{false, true} {
				t.Run(fmt.Sprintf("v%d/newline=%q/trailing=%t", version, newline, trailing), func(t *testing.T) {
					input := strings.Replace(content, `"lockfileVersion": 3`, fmt.Sprintf(`"lockfileVersion": %d`, version), 1)
					input = strings.Replace(input, "LONG_INTEGRITY", integrity, 1)
					input = strings.ReplaceAll(input, "\n", newline)
					if trailing {
						input += newline
					}
					result, err := Parse("npm-shrinkwrap.json", []byte(input))
					if err != nil {
						t.Fatal(err)
					}
					want := []Dependency{
						{Name: "direct", Version: "1.0.0", DirectKnown: true, Scope: Runtime, Direct: true, Integrity: integrity, PURL: "pkg:npm/direct@1.0.0", Ecosystem: "npm"},
						{Name: "@scope/nested", Version: "2.0.0", DirectKnown: true, Scope: Development, PURL: "pkg:npm/%40scope/nested@2.0.0", Ecosystem: "npm"},
						{Name: "last", Version: "3.0.0", DirectKnown: true, Scope: Optional, PURL: "pkg:npm/last@3.0.0", Ecosystem: "npm"},
					}
					if !reflect.DeepEqual(result.Dependencies, want) {
						t.Fatal("dependency fields or order differ")
					}
				})
			}
		}
	}
}

func TestNPMLockfileEmptyDependencies(t *testing.T) {
	for _, content := range []string{
		`{"lockfileVersion":1,"dependencies":{}}`,
		"{\n  \"lockfileVersion\": 3,\n  \"packages\": {\n  }\n}",
		"{\n  \"lockfileVersion\": 3,\n  \"packages\": {\n    \"node_modules/\": {\n      \"version\": \"1.0.0\"\n    }\n  }\n}",
	} {
		result, err := Parse("package-lock.json", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if result.Dependencies != nil {
			t.Fatalf("expected nil dependencies, got %+v", result.Dependencies)
		}
	}
}

func TestNPMV2LockfileCRLF(t *testing.T) {
	content, err := os.ReadFile("testdata/npm/npm-lockfile-version-2/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	lf := bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	for _, filename := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
		t.Run(filename, func(t *testing.T) {
			want, err := Parse(filename, lf)
			if err != nil {
				t.Fatal(err)
			}
			if len(want.Dependencies) != 3 {
				t.Fatalf("LF fixture has %d dependencies, want 3", len(want.Dependencies))
			}
			got, err := Parse(filename, crlf)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("CRLF result differs from LF: got %d dependencies, want %d", len(got.Dependencies), len(want.Dependencies))
			}
		})
	}
}

func sortedDependencies(deps []Dependency) []Dependency {
	sorted := append([]Dependency(nil), deps...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Version < b.Version
	})
	return sorted
}

// requireCompactEquivalence reparses the lockfile with its whitespace removed
// and requires the same dependencies.
func requireCompactEquivalence(t *testing.T, filename string, content []byte, want []Dependency) {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, content); err != nil {
		t.Fatal(err)
	}
	result, err := Parse(filename, compact.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sortedDependencies(result.Dependencies), sortedDependencies(want)) {
		t.Fatalf("compact JSON gave %+v, want %+v", result.Dependencies, want)
	}
}

func TestNPMLockfileCompactJSON(t *testing.T) {
	paths := []string{
		"npm/package-lock.json",
		"npm/npm-lockfile-version-1/package-lock.json",
		"npm/npm-lockfile-version-2/package-lock.json",
		"npm/npm-lockfile-version-3/package-lock.json",
		"npm/npm-local-file/package-lock.json",
		"misc/multiple_versions/package-lock.json",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile("testdata/" + path)
			if err != nil {
				t.Fatal(err)
			}
			want, err := Parse("package-lock.json", content)
			if err != nil {
				t.Fatal(err)
			}
			if len(want.Dependencies) == 0 {
				t.Fatal("fixture has no dependencies")
			}
			requireCompactEquivalence(t, "package-lock.json", content, want.Dependencies)
		})
	}
}

func TestNPMLockfileRootEntryLast(t *testing.T) {
	content := []byte(`{"lockfileVersion":3,"packages":{` +
		`"node_modules/direct":{"version":"1.0.0"},` +
		`"node_modules/transitive":{"version":"2.0.0"},` +
		`"":{"name":"example","dependencies":{"direct":"^1.0.0"}}}}`)
	result, err := Parse("package-lock.json", content)
	if err != nil {
		t.Fatal(err)
	}
	want := []Dependency{
		{Name: "direct", Version: "1.0.0", DirectKnown: true, Scope: Runtime, Direct: true, PURL: "pkg:npm/direct@1.0.0", Ecosystem: "npm"},
		{Name: "transitive", Version: "2.0.0", DirectKnown: true, Scope: Runtime, PURL: "pkg:npm/transitive@2.0.0", Ecosystem: "npm"},
	}
	if !reflect.DeepEqual(result.Dependencies, want) {
		t.Fatalf("got %+v, want %+v", result.Dependencies, want)
	}
}

func TestNPMV1LockfilePackagesDependency(t *testing.T) {
	content := []byte(`{
  "lockfileVersion": 1,
  "dependencies": {
    "packages": {
      "version": "0.0.8"
    },
    "is-number": {
      "version": "7.0.0"
    }
  }
}`)
	want := []Dependency{
		{Name: "is-number", Version: "7.0.0", Scope: Runtime, PURL: "pkg:npm/is-number@7.0.0", Ecosystem: "npm"},
		{Name: "packages", Version: "0.0.8", Scope: Runtime, PURL: "pkg:npm/packages@0.0.8", Ecosystem: "npm"},
	}
	for _, filename := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
		t.Run(filename, func(t *testing.T) {
			result, err := Parse(filename, content)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sortedDependencies(result.Dependencies), want) {
				t.Fatalf("got %+v, want %+v", result.Dependencies, want)
			}
			requireCompactEquivalence(t, filename, content, want)
		})
	}
}

const (
	npmGitBranchCommit = "89abcdef0123456789abcdef0123456789abcdef"
	npmGitURLCommit    = "0011223344556677889900112233445566778899"
	npmGitSSHCommit    = "fedcba9876543210fedcba9876543210fedcba98"
	npmGitURLRepo      = "git+https://github.com/owner/giturl-dep.git"
	npmGitSSHRepo      = "git+ssh://git@github.com/owner/ssh-dep.git"
	npmGitURLQualifier = "?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fgiturl-dep.git%40" + npmGitURLCommit
	npmGitSSHQualifier = "?vcs_url=git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Fssh-dep.git%40" + npmGitSSHCommit
)

func npmGitPrivateDependency(direct bool) Dependency {
	return Dependency{
		Name: "private-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", Direct: direct,
		RegistryURL: "https://npm.example.com/private-dep/-/private-dep-1.0.0.tgz",
		PURL:        "pkg:npm/private-dep@1.0.0?repository_url=https:%2F%2Fnpm.example.com",
	}
}

func TestNPMLockfileGitDependencies(t *testing.T) {
	lodash := Dependency{
		Name: "lodash", Version: "4.17.21", Scope: Runtime, Ecosystem: "npm",
		RegistryURL: "https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz",
		PURL:        "pkg:npm/lodash@4.17.21",
	}
	known := func(dep Dependency) Dependency {
		dep.DirectKnown = true
		return dep
	}
	tests := []struct {
		fixture string
		want    []Dependency
	}{
		{"testdata/npm/npm-lockfile-v1-git/package-lock.json", []Dependency{
			{
				Name: "archive", Scope: Development, Ecosystem: "npm",
				Source: Source{Kind: SourceURL, Value: "https://example.org/archive.tgz#fragment"},
				PURL:   "pkg:npm/archive?download_url=https:%2F%2Fexample.org%2Farchive.tgz%23fragment",
			},
			{
				Name: "branch-dep", Scope: Runtime, Ecosystem: "npm",
				Source: Source{Kind: SourceGitHub, Value: "owner/branch-dep", Ref: npmGitBranchCommit},
				PURL:   "pkg:npm/branch-dep?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fbranch-dep.git%40" + npmGitBranchCommit,
			},
			{
				Name: "giturl-dep", Scope: Runtime, Ecosystem: "npm",
				Source: Source{Kind: SourceGit, Value: npmGitURLRepo, Ref: npmGitURLCommit},
				PURL:   "pkg:npm/giturl-dep" + npmGitURLQualifier,
			},
			lodash,
			npmGitPrivateDependency(false),
			{
				Name: "ssh-dep", Scope: Runtime, Ecosystem: "npm",
				Source: Source{Kind: SourceGit, Value: npmGitSSHRepo, Ref: npmGitSSHCommit},
				PURL:   "pkg:npm/ssh-dep" + npmGitSSHQualifier,
			},
		}},
		{"testdata/npm/npm-lockfile-v3-git/package-lock.json", []Dependency{
			{
				Name: "@Owner/packages-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				RegistryURL: "https://npm.pkg.github.com/download/@Owner/packages-dep/1.0.0/5e203fd931ddc7f1f1cc29538865e7bd81b9aed3",
				PURL:        "pkg:npm/%40Owner/packages-dep@1.0.0?repository_url=https:%2F%2Fnpm.pkg.github.com",
			},
			{
				Name: "@jsr/std__path", Version: "1.0.8", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				RegistryURL: "https://npm.jsr.io/~/11/@jsr/std__path/1.0.8.tgz",
				PURL:        "pkg:npm/%40jsr/std__path@1.0.8?repository_url=https:%2F%2Fnpm.jsr.io",
			},
			{
				Name: "archive", Version: "2.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://example.org/archive.tgz"},
				PURL:   "pkg:npm/archive@2.0.0?download_url=https:%2F%2Fexample.org%2Farchive.tgz",
			},
			{
				Name: "gitlab-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceGit, Value: "gitlab:owner/gitlab-dep.git", Ref: npmGitBranchCommit},
				PURL:   "pkg:npm/gitlab-dep@1.0.0?vcs_url=git%2Bhttps:%2F%2Fgitlab.com%2Fowner%2Fgitlab-dep.git%40" + npmGitBranchCommit,
			},
			{
				Name: "giturl-dep", Version: "3.0.1", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceGit, Value: npmGitURLRepo, Ref: npmGitURLCommit},
				PURL:   "pkg:npm/giturl-dep@3.0.1" + npmGitURLQualifier,
			},
			{
				Name: "job", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://gitlab.com/acme/job/-/jobs/123/artifacts/raw/job-1.0.0.tgz"},
				PURL:   "pkg:npm/job@1.0.0?download_url=https:%2F%2Fgitlab.com%2Facme%2Fjob%2F-%2Fjobs%2F123%2Fartifacts%2Fraw%2Fjob-1.0.0.tgz",
			},
			known(lodash),
			{
				Name: "padded-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				RegistryURL: "https://npm.example.com/padded-dep/-/padded-dep-1.0.0.tgz",
				PURL:        "pkg:npm/padded-dep@1.0.0?repository_url=https:%2F%2Fnpm.example.com",
			},
			{
				Name: "password-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceGit, Value: "git+ssh://user@git.example.com/owner/password-dep.git", Ref: npmGitBranchCommit},
				PURL:   "pkg:npm/password-dep@1.0.0?vcs_url=git%2Bssh:%2F%2Fuser%40git.example.com%2Fowner%2Fpassword-dep.git%40" + npmGitBranchCommit,
			},
			known(npmGitPrivateDependency(true)),
			{
				Name: "query-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://example.org/query-dep.tgz?from=/download/query-dep/1.0.0/abcdef"},
				PURL:   "pkg:npm/query-dep@1.0.0?download_url=https:%2F%2Fexample.org%2Fquery-dep.tgz%3Ffrom%3D%2Fdownload%2Fquery-dep%2F1.0.0%2Fabcdef",
			},
			{
				Name: "release-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://github.com/owner/mono/releases/download/release-dep/1.0.0/release-dep.tgz"},
				PURL:   "pkg:npm/release-dep@1.0.0?download_url=https:%2F%2Fgithub.com%2Fowner%2Fmono%2Freleases%2Fdownload%2Frelease-dep%2F1.0.0%2Frelease-dep.tgz",
			},
			{
				Name: "renamed-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://dl.example.com/renamed-dep/-/other-9.9.9.tgz"},
				PURL:   "pkg:npm/renamed-dep@1.0.0?download_url=https:%2F%2Fdl.example.com%2Frenamed-dep%2F-%2Fother-9.9.9.tgz",
			},
			{
				Name: "ssh-dep", Version: "1.2.3", Scope: Runtime, Ecosystem: "npm", Direct: true, DirectKnown: true,
				Source: Source{Kind: SourceGit, Value: npmGitSSHRepo, Ref: npmGitSSHCommit},
				PURL:   "pkg:npm/ssh-dep@1.2.3" + npmGitSSHQualifier,
			},
			{
				Name: "token-dep", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				RegistryURL: "https://npm.example.com/token-dep/-/token-dep-1.0.0.tgz",
				PURL:        "pkg:npm/token-dep@1.0.0?repository_url=https:%2F%2Fnpm.example.com",
			},
			{
				Name: "unversioned-dep", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceGit, Value: "git+ssh://git@github.com/owner/unversioned-dep.git", Ref: npmGitBranchCommit},
				PURL:   "pkg:npm/unversioned-dep?vcs_url=git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Funversioned-dep.git%40" + npmGitBranchCommit,
			},
			{
				Name: "widget", Version: "1.0.0", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
				Source: Source{Kind: SourceURL, Value: "https://gitlab.com/acme/widget/-/archive/abc/widget-abc.tar.gz"},
				PURL:   "pkg:npm/widget@1.0.0?download_url=https:%2F%2Fgitlab.com%2Facme%2Fwidget%2F-%2Farchive%2Fabc%2Fwidget-abc.tar.gz",
			},
		}},
	}
	for _, test := range tests {
		for _, filename := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
			t.Run(test.fixture+" as "+filename, func(t *testing.T) {
				result := parseFixture(t, test.fixture, filename)
				assertNPMDependencies(t, result.Dependencies, test.want)
			})
		}
		t.Run(test.fixture+" compacted", func(t *testing.T) {
			content, err := os.ReadFile(test.fixture)
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, content); err != nil {
				t.Fatal(err)
			}
			result, err := Parse("package-lock.json", compact.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			assertNPMDependencies(t, result.Dependencies, test.want)
		})
	}
}

func TestNPMLockfileEscapedCredentials(t *testing.T) {
	result, err := Parse("package-lock.json", []byte(`{
  "name": "example",
  "lockfileVersion": 3,
  "packages": {
    "": {
      "name": "example"
    },
    "node_modules/giturl-dep": {
      "version": "3.0.1",
      "resolved": "git+https://user:s3cret\u0040github.com/owner/giturl-dep.git#`+npmGitURLCommit+`"
    }
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	assertNPMDependencies(t, result.Dependencies, []Dependency{{
		Name: "giturl-dep", Version: "3.0.1", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
		Source: Source{Kind: SourceGit, Value: npmGitURLRepo, Ref: npmGitURLCommit},
		PURL:   "pkg:npm/giturl-dep@3.0.1" + npmGitURLQualifier,
	}})
}

func TestNPMLockfileEntryOnOneLine(t *testing.T) {
	result, err := Parse("package-lock.json", []byte(`{
  "name": "example",
  "lockfileVersion": 3,
  "packages": {
    "": {
      "name": "example"
    },
    "node_modules/ssh-dep": {
      "resolved": "`+npmGitSSHRepo+`#`+npmGitSSHCommit+`"
    },
    "node_modules/lodash": {"version": "4.17.21", "resolved": "https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz"}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	assertNPMDependencies(t, result.Dependencies, []Dependency{
		{
			Name: "lodash", Version: "4.17.21", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
			RegistryURL: "https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz",
			PURL:        "pkg:npm/lodash@4.17.21",
		},
		{
			Name: "ssh-dep", Scope: Runtime, Ecosystem: "npm", DirectKnown: true,
			Source: Source{Kind: SourceGit, Value: npmGitSSHRepo, Ref: npmGitSSHCommit},
			PURL:   "pkg:npm/ssh-dep" + npmGitSSHQualifier,
		},
	})
}

func TestNPMLsGitDependencies(t *testing.T) {
	result, err := Parse("npm-ls.json", []byte(`{"name": "example", "dependencies": {
		"ssh-dep": {"version": "1.2.3", "resolved": "`+npmGitSSHRepo+`#`+npmGitSSHCommit+`"},
		"private-dep": {"version": "1.0.0", "resolved": "https://user:s3cret@npm.example.com/private-dep/-/private-dep-1.0.0.tgz"}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	assertNPMDependencies(t, result.Dependencies, []Dependency{
		npmGitPrivateDependency(false),
		{
			Name: "ssh-dep", Version: "1.2.3", Scope: Runtime, Ecosystem: "npm",
			Source: Source{Kind: SourceGit, Value: npmGitSSHRepo, Ref: npmGitSSHCommit},
			PURL:   "pkg:npm/ssh-dep@1.2.3" + npmGitSSHQualifier,
		},
	})
}

func assertNPMDependencies(t *testing.T, dependencies, want []Dependency) {
	t.Helper()
	got := sortedDependencies(dependencies)
	if len(got) != len(want) {
		t.Fatalf("got %d dependencies, want %d", len(got), len(want))
	}
	for i, dep := range got {
		if !reflect.DeepEqual(dep, want[i]) {
			t.Errorf("dependency = %+v, want %+v", dep, want[i])
		}
	}
}
