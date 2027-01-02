package manifests

import (
	"errors"
	"slices"
	"testing"
)

func lockfileCandidates(t *testing.T, files map[string]string, nested ...DiscoveredManifest) []LockfileCandidate {
	t.Helper()
	reader := mapFSReader(files)
	found, warnings := DiscoverManifests(reader)
	if len(warnings) != 0 {
		t.Fatalf("DiscoverManifests warnings: %v", warnings)
	}
	got, warnings := DiscoverLockfiles(reader, append(found, nested...))
	if len(warnings) != 0 {
		t.Fatalf("DiscoverLockfiles warnings: %v", warnings)
	}
	return got
}

func assertLockfileCandidates(t *testing.T, got, want []LockfileCandidate) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("DiscoverLockfiles() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestDiscoverLockfilesReturnsEveryCandidate(t *testing.T) {
	got := lockfileCandidates(t, map[string]string{
		"package.json":      `{"name":"app"}`,
		"package-lock.json": `{"lockfileVersion":3}`,
		"yarn.lock":         "",
		"Cargo.lock":        "",
	})
	assertLockfileCandidates(t, got, []LockfileCandidate{
		{Manifest: "package.json", Lockfile: "package-lock.json", Ecosystem: "npm"},
		{Manifest: "package.json", Lockfile: "yarn.lock", Ecosystem: "npm"},
	})
}

func TestDiscoverLockfilesWorkspaces(t *testing.T) {
	got := lockfileCandidates(t, map[string]string{
		"package.json":                `{"name":"root"}`,
		"pnpm-workspace.yaml":         "packages: ['apps/*']\n",
		"pnpm-lock.yaml":              "",
		"apps/web/package.json":       `{"name":"web"}`,
		"apps/[id]/package.json":      `{"name":"id"}`,
		"apps/[id]/pnpm-lock.yaml":    "",
		"Cargo.toml":                  "[workspace]\nmembers = ['crates/core']\n",
		"Cargo.lock":                  "",
		"crates/core/Cargo.toml":      "[package]\n",
		"examples/demo/package.json":  `{"name":"demo"}`,
		"examples/demo/yarn.lock":     "",
		"examples/empty/package.json": `{"name":"empty"}`,
		"examples/demo/sub/bun.lock":  "",
		"apps/web/src/composer.lock":  "",
		"apps/web/src/yarn.lock":      "",
	},
		DiscoveredManifest{Path: "examples/demo/package.json", Ecosystem: "npm", Kind: Manifest},
		DiscoveredManifest{Path: "examples/empty/package.json", Ecosystem: "npm", Kind: Manifest},
	)
	assertLockfileCandidates(t, got, []LockfileCandidate{
		{Manifest: "Cargo.toml", Lockfile: "Cargo.lock", Ecosystem: "cargo"},
		{Manifest: "apps/[id]/package.json", Lockfile: "apps/[id]/pnpm-lock.yaml", Ecosystem: "npm"},
		{Manifest: "apps/[id]/package.json", Lockfile: "pnpm-lock.yaml", Ecosystem: "npm"},
		{Manifest: "apps/web/package.json", Lockfile: "pnpm-lock.yaml", Ecosystem: "npm"},
		{Manifest: "crates/core/Cargo.toml", Lockfile: "Cargo.lock", Ecosystem: "cargo"},
		{Manifest: "examples/demo/package.json", Lockfile: "examples/demo/yarn.lock", Ecosystem: "npm"},
		{Manifest: "package.json", Lockfile: "pnpm-lock.yaml", Ecosystem: "npm"},
	})
}

func TestDiscoverLockfilesPairsToolsOfOneEcosystem(t *testing.T) {
	got := lockfileCandidates(t, map[string]string{
		"Pipfile":          "",
		"Pipfile.lock":     "{}",
		"pyproject.toml":   "",
		"poetry.lock":      "",
		"requirements.txt": "",
		"pylock.toml":      "",
		"Gemfile":          "",
		"Gemfile.lock":     "",
		"app.gemspec":      "",
		"gems.rb":          "",
		"pom.xml":          "<project/>",
		"build.gradle":     "",
		"gradle.lockfile":  "",
	})
	assertLockfileCandidates(t, got, []LockfileCandidate{
		{Manifest: "Gemfile", Lockfile: "Gemfile.lock", Ecosystem: "gem"},
		{Manifest: "Pipfile", Lockfile: "Pipfile.lock", Ecosystem: "pypi"},
		{Manifest: "Pipfile", Lockfile: "pylock.toml", Ecosystem: "pypi"},
		{Manifest: "app.gemspec", Lockfile: "Gemfile.lock", Ecosystem: "gem"},
		{Manifest: "build.gradle", Lockfile: "gradle.lockfile", Ecosystem: "maven"},
		{Manifest: "pyproject.toml", Lockfile: "poetry.lock", Ecosystem: "pypi"},
		{Manifest: "pyproject.toml", Lockfile: "pylock.toml", Ecosystem: "pypi"},
		{Manifest: "requirements.txt", Lockfile: "pylock.toml", Ecosystem: "pypi"},
	})
}

// Every name in the table has to be a file that Identify knows, or the entry
// has no effect.
func TestLockfileManifestsNamesAreRecognized(t *testing.T) {
	for lockfile, patterns := range lockfileManifests {
		ecosystem, kind, ok := Identify(lockfile)
		if !ok || kind != Lockfile {
			t.Errorf("%s is not a recognized lockfile", lockfile)
			continue
		}
		for _, pattern := range patterns {
			name := pattern
			if name[0] == '*' {
				name = "app" + name[1:]
			}
			if manifestEcosystem, kind, ok := Identify(name); !ok || kind != Manifest || manifestEcosystem != ecosystem {
				t.Errorf("%s: %s is not a recognized %s manifest", lockfile, pattern, ecosystem)
			}
		}
	}
}

func TestDiscoverLockfilesReaderErrors(t *testing.T) {
	if _, warnings := DiscoverLockfiles(nil, nil); len(warnings) != 1 {
		t.Errorf("warnings for a nil reader = %v", warnings)
	}

	failure := errors.New("no listing")
	got, warnings := DiscoverLockfiles(errorRepositoryReader{err: failure}, []DiscoveredManifest{
		{Path: "package.json", Ecosystem: "npm", Kind: Manifest},
		{Path: "Cargo.toml", Ecosystem: "cargo", Kind: Manifest},
	})
	if len(got) != 0 || len(warnings) != 1 || !errors.Is(warnings[0], failure) {
		t.Errorf("DiscoverLockfiles() = %v, %v", got, warnings)
	}
}
