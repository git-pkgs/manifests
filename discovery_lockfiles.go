package manifests

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// LockfileCandidate links a manifest to a lockfile that could supply its
// resolved versions. Both are repository-relative paths.
type LockfileCandidate struct {
	Manifest  string
	Lockfile  string
	Ecosystem string
}

// lockfileManifests names the manifests that a lockfile resolves, in
// ecosystems where several tools have a lockfile of their own. A lockfile that
// is not listed is a candidate for every manifest of its ecosystem.
var lockfileManifests = map[string][]string{
	"Berksfile.lock":       {"Berksfile", "metadata.rb", "metadata.json"},
	"Policyfile.lock.json": {"Policyfile.rb"},

	"cpanfile.snapshot": {"cpanfile"},

	"Gemfile.lock": {"Gemfile", "*.gemspec"},
	"gems.locked":  {"gems.rb", "*.gemspec"},

	"go.graph":                      {"go.mod"},
	"go.mod.graph":                  {"go.mod"},
	"go.modgraph":                   {"go.mod"},
	"go-resolved-dependencies.json": {"go.mod"},
	"glide.lock":                    {"glide.yaml"},
	"Gopkg.lock":                    {"Gopkg.toml"},

	"cabal.config":         {"cabal.project", "*.cabal"},
	"cabal.project.freeze": {"cabal.project", "*.cabal"},
	"stack.yaml.lock":      {"stack.yaml", "*.cabal"},

	"Chart.lock":        {"Chart.yaml"},
	"requirements.lock": {"requirements.yaml"},

	"mix.lock":   {"mix.exs"},
	"rebar.lock": {"rebar.config"},

	"dependencies.lock":                {"build.gradle", "build.gradle.kts"},
	"gradle.lockfile":                  {"build.gradle", "build.gradle.kts"},
	"gradle-dependencies-q.txt":        {"build.gradle", "build.gradle.kts"},
	"gradle-html-dependency-report.js": {"build.gradle", "build.gradle.kts"},
	"maven-resolved-dependencies.txt":  {"pom.xml"},
	"maven.graph.json":                 {"pom.xml"},

	"packages.lock.json":  {"*.csproj", "*.fsproj", "*.vbproj"},
	"project.assets.json": {"*.csproj", "*.fsproj", "*.vbproj"},
	"project.lock.json":   {"project.json", "Project.json"},
	"Project.lock.json":   {"project.json", "Project.json"},

	"Pipfile.lock":      {"Pipfile"},
	"pipenv.graph.json": {"Pipfile"},
	"poetry.lock":       {"pyproject.toml"},
	// A pyproject.toml can leave its dependencies to setup.cfg or setup.py.
	"pdm.lock": {"pyproject.toml", "setup.cfg", "setup.py"},
	"uv.lock":  {"pyproject.toml", "setup.cfg", "setup.py"},
}

// DiscoverLockfiles returns the lockfiles that could supply resolved versions
// for each manifest in found, usually the result of DiscoverManifests. A
// candidate is in the manifest's own directory or, for a workspace member, in
// the directory of the workspace configuration in ParentPath. When a manifest
// has several candidates all of them are returned, without choosing one.
// Warnings report directories that could not be listed.
func DiscoverLockfiles(reader RepositoryReader, found []DiscoveredManifest) ([]LockfileCandidate, []error) {
	if reader == nil {
		return nil, []error{errors.New("nil repository reader")}
	}

	var candidates []LockfileCandidate
	var warnings []error
	directories := make(map[string][]DiscoveredManifest)
	lockfilesIn := func(dir string) []DiscoveredManifest {
		lockfiles, listed := directories[dir]
		if !listed {
			var err error
			if lockfiles, err = listLockfiles(reader, dir); err != nil {
				warnings = append(warnings, fmt.Errorf("listing lockfiles in %s: %w", dir, err))
			}
			directories[dir] = lockfiles
		}
		return lockfiles
	}

	for _, manifest := range found {
		if manifest.Kind != Manifest {
			continue
		}
		dirs := []string{path.Dir(manifest.Path)}
		if manifest.ParentPath != "" {
			dirs = append(dirs, path.Dir(manifest.ParentPath))
		}
		for _, dir := range slices.Compact(dirs) {
			for _, lockfile := range lockfilesIn(dir) {
				if lockfile.Ecosystem == manifest.Ecosystem && lockfileResolves(lockfile.Path, manifest.Path) {
					candidates = append(candidates, LockfileCandidate{
						Manifest:  manifest.Path,
						Lockfile:  lockfile.Path,
						Ecosystem: manifest.Ecosystem,
					})
				}
			}
		}
	}

	slices.SortFunc(candidates, func(a, b LockfileCandidate) int {
		return cmp.Or(
			cmp.Compare(a.Manifest, b.Manifest),
			cmp.Compare(a.Lockfile, b.Lockfile),
			cmp.Compare(a.Ecosystem, b.Ecosystem),
		)
	})
	return slices.Compact(candidates), warnings
}

// listLockfiles returns the lockfiles directly in dir.
func listLockfiles(reader RepositoryReader, dir string) ([]DiscoveredManifest, error) {
	matches, err := reader.Glob(path.Join(globEscaper.Replace(dir), "*"))
	if err != nil {
		return nil, err
	}
	var lockfiles []DiscoveredManifest
	for _, match := range matches {
		name, ok := normalizeRepositoryPath(match)
		if !ok {
			continue
		}
		for _, identified := range IdentifyAll(name) {
			if identified.Kind == Lockfile {
				lockfiles = append(lockfiles, DiscoveredManifest{
					Path: name, Ecosystem: identified.Ecosystem, Kind: Lockfile,
				})
			}
		}
	}
	return lockfiles, nil
}

// globEscaper escapes the characters with a meaning in a doublestar pattern,
// so a directory such as "apps/[id]" stands for itself.
var globEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `{`, `\{`)

// lockfileResolves reports whether a lockfile can hold the versions of a
// manifest from the same ecosystem.
func lockfileResolves(lockfile, manifest string) bool {
	patterns, listed := lockfileManifests[path.Base(lockfile)]
	if !listed {
		return true
	}
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		matched, _ := path.Match(pattern, path.Base(manifest))
		return matched
	})
}
