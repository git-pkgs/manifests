package flix

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"
)

func init() {
	core.Register("flix", core.Manifest, manifestParser{}, core.ExactMatch("flix.toml"))
	core.Register("flix", core.Supplement, lockParser{}, core.ExactMatch("packages.lock"))
}

var (
	githubID    = regexp.MustCompile(`^github:([A-Za-z0-9_-]+)/([A-Za-z0-9._-]+)$`)
	flixVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	mavenID     = regexp.MustCompile(`^[A-Za-z0-9._-]+:[A-Za-z0-9._-]+$`)
	jarName     = regexp.MustCompile(`^[A-Za-z0-9._-]+\.jar$`)
)

// Flix names a dependency by its repository. Only the supplement identifies
// a specific version in the PURL, even when a manifest declares an exact version.
func githubDependency(name, version string, kind core.Kind) (core.Dependency, error) {
	id := githubID.FindStringSubmatch(name)
	if id == nil {
		return core.Dependency{}, fmt.Errorf("invalid Flix package identifier %q", name)
	}
	if !flixVersion.MatchString(version) {
		return core.Dependency{}, fmt.Errorf("invalid Flix version %q for %q", version, name)
	}
	owner, repo := id[1], id[2]
	var purlVersion string
	if kind == core.Supplement {
		purlVersion = version
	}
	return core.Dependency{
		Name:      name,
		Version:   version,
		Scope:     core.Runtime,
		Ecosystem: "github",
		PURL:      purl.New("github", owner, repo, purlVersion, nil).String(),
		Source:    core.Source{Kind: core.SourceGitHub, Value: owner + "/" + repo},
	}, nil
}

type manifestParser struct{}

func (manifestParser) Parse(filename string, content []byte) (*core.Result, error) {
	var manifest struct {
		Package struct {
			Name       any    `toml:"name"`
			Repository string `toml:"repository"`
			Version    string `toml:"version"`
			License    string `toml:"license"`
		} `toml:"package"`
		Dependencies map[string]any    `toml:"dependencies"`
		Maven        map[string]string `toml:"mvn-dependencies"`
		Jars         map[string]string `toml:"jar-dependencies"`
	}
	meta, err := toml.Decode(string(content), &manifest)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	// A scalar decoded into a map can look like an empty dependency table.
	for _, section := range []string{"dependencies", "mvn-dependencies", "jar-dependencies"} {
		if typ := meta.Type(section); typ != "" && typ != "Hash" {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("%s must be a table", section)}
		}
	}

	// Flix uses the published repository as the display name. Only fall
	// back to a legacy name if the manifest does not give a repository.
	pkg := manifest.Package
	name, _ := pkg.Name.(string)
	if pkg.Repository != "" {
		if !githubID.MatchString(pkg.Repository) {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("invalid Flix repository %q", pkg.Repository)}
		}
		name = strings.TrimPrefix(pkg.Repository, "github:")
	}
	result := &core.Result{Name: name, Version: pkg.Version}
	if pkg.License != "" {
		result.Licenses = []string{pkg.License}
	}

	for _, name := range slices.Sorted(maps.Keys(manifest.Dependencies)) {
		version, err := dependencyVersion(manifest.Dependencies[name])
		if err != nil {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("dependencies.%q: %w", name, err)}
		}
		dep, err := githubDependency(name, version, core.Manifest)
		if err != nil {
			return nil, &core.ParseError{Filename: filename, Err: err}
		}
		addManifestDependency(result, "dependencies", dep)
	}
	for _, name := range slices.Sorted(maps.Keys(manifest.Maven)) {
		version := manifest.Maven[name]
		if !mavenID.MatchString(name) || strings.TrimSpace(version) == "" {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("invalid Maven dependency %q", name)}
		}
		addManifestDependency(result, "mvn-dependencies", core.Dependency{
			Name: name, Version: version, Ecosystem: "maven",
		})
	}
	for _, name := range slices.Sorted(maps.Keys(manifest.Jars)) {
		raw, ok := jarURL(manifest.Jars[name])
		if !jarName.MatchString(name) || !ok {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("invalid JAR dependency %q", name)}
		}
		addManifestDependency(result, "jar-dependencies", core.Dependency{
			Name: name, NoPURL: true, Source: core.Source{Kind: core.SourceURL, Value: raw},
		})
	}
	return result, nil
}

// A mount is a local import name. Neither it nor the security policy
// (permissions in older manifests) affects the package coordinate.
func dependencyVersion(value any) (string, error) {
	if table, ok := value.(map[string]any); ok {
		for _, key := range []string{"mount", "security"} {
			if field, present := table[key]; present {
				if _, ok := field.(string); !ok {
					return "", fmt.Errorf("%s must be a string", key)
				}
			}
		}
		value = table["version"]
	}
	version, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("expected a version string or a table with a version string")
	}
	return version, nil
}

func jarURL(value string) (string, bool) {
	raw, ok := strings.CutPrefix(value, "url:")
	if !ok {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return "", false
	}
	if u.Scheme == "file" {
		return raw, u.Path != ""
	}
	return raw, u.Hostname() != ""
}

func addManifestDependency(result *core.Result, section string, dep core.Dependency) {
	dep.Scope = core.Runtime
	dep.Direct = true
	dep.DirectKnown = true
	result.Dependencies = append(result.Dependencies, dep)
	result.Declarations = append(result.Declarations, core.Declaration{
		Name:      dep.Name,
		Version:   dep.Version,
		Scope:     dep.Scope,
		Direct:    dep.Direct,
		Ecosystem: dep.Ecosystem,
		PURL:      dep.PURL,
		NoPURL:    dep.NoPURL,
		Source:    dep.Source,
		Location:  section + "/" + url.PathEscape(dep.Name),
	})
}
