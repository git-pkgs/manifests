package cargo

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// Cargo.toml - manifest
	core.Register("cargo", core.Manifest, &cargoTomlParser{}, core.ExactMatch("Cargo.toml"))

	// Cargo.lock - lockfile
	core.Register("cargo", core.Lockfile, &cargoLockParser{}, core.ExactMatch("Cargo.lock"))
}

// cargoTomlParser parses Cargo.toml files.
type cargoTomlParser struct{}

// inheritableString decodes a Cargo [package] field that may be a literal
// string or the workspace-inheritance table form {workspace = true}. The
// inherited value is not resolvable from a single file, so the table form
// yields the zero value instead of failing the whole decode.
type inheritableString string

func (s *inheritableString) UnmarshalTOML(v any) error {
	if str, ok := v.(string); ok {
		*s = inheritableString(str)
	}
	return nil
}

func (p *cargoTomlParser) Parse(filename string, content []byte) (*core.Result, error) {
	var cargo struct {
		Package struct {
			RustVersion any               `toml:"rust-version"`
			Edition     any               `toml:"edition"`
			Name        string            `toml:"name"`
			Version     inheritableString `toml:"version"`
			License     inheritableString `toml:"license"`
			LicenseFile inheritableString `toml:"license-file"`
			Build       any               `toml:"build"`
		} `toml:"package"`
		Dependencies      map[string]any `toml:"dependencies"`
		DevDependencies   map[string]any `toml:"dev-dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
		Target            map[string]struct {
			Dependencies      map[string]any `toml:"dependencies"`
			DevDependencies   map[string]any `toml:"dev-dependencies"`
			BuildDependencies map[string]any `toml:"build-dependencies"`
		} `toml:"target"`
		Workspace struct {
			Dependencies map[string]any `toml:"dependencies"`
		} `toml:"workspace"`
		Patch   any `toml:"patch"`
		Replace any `toml:"replace"`
	}

	metadata, err := toml.Decode(string(content), &cargo)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	pkgName := cargo.Package.Name

	collectCargoDependencies(&deps, cargo.Dependencies, core.Runtime)
	collectCargoDependencies(&deps, cargo.DevDependencies, core.Development)
	collectCargoDependencies(&deps, cargo.BuildDependencies, core.Build)
	collectCargoDeclarations(&declarations, "dependencies", cargo.Dependencies, core.Runtime, pkgName)
	collectCargoDeclarations(&declarations, "dev-dependencies", cargo.DevDependencies, core.Development, pkgName)
	collectCargoDeclarations(&declarations, "build-dependencies", cargo.BuildDependencies, core.Build, pkgName)
	for target, groups := range cargo.Target {
		prefix := "target/" + url.PathEscape(target) + "/"
		collectCargoDeclarations(&declarations, prefix+"dependencies", groups.Dependencies, core.Runtime, pkgName)
		collectCargoDeclarations(&declarations, prefix+"dev-dependencies", groups.DevDependencies, core.Development, pkgName)
		collectCargoDeclarations(&declarations, prefix+"build-dependencies", groups.BuildDependencies, core.Build, pkgName)
	}
	collectCargoDeclarations(&declarations, "workspace/dependencies", cargo.Workspace.Dependencies, core.Runtime, pkgName)

	// Filter out self-reference
	filtered := deps[:0]
	for _, d := range deps {
		if d.Name != pkgName {
			filtered = append(filtered, d)
		}
	}

	var licenses []string
	if cargo.Package.License != "" {
		licenses = []string{string(cargo.Package.License)}
	}
	var scripts map[string][]string
	switch build := cargo.Package.Build.(type) {
	case string:
		core.AddScript(&scripts, "build", build)
	case bool:
		if build {
			core.AddScript(&scripts, "build", "build.rs")
		}
	}
	var requirements []core.Requirement
	if v, ok := cargo.Package.RustVersion.(string); ok {
		requirements = append(requirements, core.Requirement{Kind: core.RequirementRuntime, Name: "rust", Constraint: v})
	}
	if v, ok := cargo.Package.Edition.(string); ok {
		requirements = append(requirements, core.Requirement{Kind: core.RequirementEdition, Name: "rust", Constraint: v})
	}
	return &core.Result{
		Name:         pkgName,
		Version:      string(cargo.Package.Version),
		Licenses:     licenses,
		LicenseFile:  string(cargo.Package.LicenseFile),
		Requirements: requirements,
		Scripts:      scripts,
		Dependencies: filtered,
		Declarations: declarations,
		Replacements: cargoReplacements(metadata.Keys(), cargo.Patch, cargo.Replace),
	}, nil
}

// cargoReplacements records [patch.<source>] and [replace] entries in source
// order, without applying them.
func cargoReplacements(keys []toml.Key, patch, replace any) []core.Replacement {
	patches, _ := patch.(map[string]any)
	replaces, _ := replace.(map[string]any)
	if len(patches) == 0 && len(replaces) == 0 {
		return nil
	}
	var replacements []core.Replacement
	seen := make(map[string]bool)
	for _, key := range keys {
		var replacement core.Replacement
		var value any
		switch {
		case len(key) >= 3 && key[0] == "patch":
			registry, _ := patches[key[1]].(map[string]any)
			value = registry[key[2]]
			replacement.Name = key[2]
			replacement.Location = "patch/" + url.PathEscape(key[1]) + "/" + url.PathEscape(key[2])
			if properties, ok := value.(map[string]any); ok {
				if name, ok := properties["package"].(string); ok && name != "" {
					replacement.Name = name
				}
			}
		case len(key) >= 2 && key[0] == "replace":
			value = replaces[key[1]]
			replacement.Name, replacement.Version = cargoPackageIDSpec(key[1])
			replacement.Location = "replace/" + url.PathEscape(key[1])
		default:
			continue
		}
		if !isCargoReplacementValue(value) || seen[replacement.Location] {
			continue
		}
		seen[replacement.Location] = true
		replacement.Source = cargoReplacementSource(value)
		if properties, ok := value.(map[string]any); ok {
			replacement.ReplacementVersion, _ = properties["version"].(string)
		} else if version, ok := value.(string); ok {
			replacement.ReplacementVersion = version
		}
		replacements = append(replacements, replacement)
	}
	return replacements
}

// isCargoReplacementValue reports whether a patch or replace value is a
// dependency table or a version string, the forms Cargo accepts.
func isCargoReplacementValue(value any) bool {
	switch value.(type) {
	case map[string]any, string:
		return true
	}
	return false
}

// cargoPackageIDSpec splits a package ID spec such as "foo:0.1.0",
// "foo@0.1.0" or "https://github.com/rust-lang/crates.io-index#foo@0.1.0".
// A URL with no name in its fragment, as in "https://github.com/x/foo#1.0.0",
// names the package by its last path segment.
func cargoPackageIDSpec(spec string) (string, string) {
	location, fragment, hasFragment := strings.Cut(spec, "#")
	if !hasFragment && !strings.Contains(spec, "://") {
		fragment = spec
	}
	if index := strings.IndexAny(fragment, ":@"); index >= 0 {
		return fragment[:index], fragment[index+1:]
	}
	if fragment != "" && (fragment[0] < '0' || fragment[0] > '9') {
		return fragment, ""
	}
	location, _, _ = strings.Cut(location, "?")
	location = strings.TrimRight(location, "/")
	return location[strings.LastIndex(location, "/")+1:], fragment
}

// cargoReplacementSource returns the git, path or registry source of a patch
// or replace entry.
func cargoReplacementSource(value any) core.Source {
	if properties, ok := value.(map[string]any); ok {
		if path, ok := properties["path"].(string); ok {
			return core.Source{Kind: core.SourcePath, Value: path}
		}
	}
	return extractCargoSource(value)
}

// collectCargoDependencies appends the dependency inventory from one Cargo
// dependency table.
func collectCargoDependencies(dependencies *[]core.Dependency, values map[string]any, scope core.Scope) {
	for name, value := range values {
		if isLocalCargoDep(value) {
			continue
		}
		*dependencies = append(*dependencies, core.Dependency{
			Name:    name,
			Version: extractCargoVersion(value),
			Scope:   scope,
			Direct:  true,
			Source:  extractCargoSource(value),
		})
	}
}

// collectCargoDeclarations appends source declarations from one Cargo
// dependency table.
func collectCargoDeclarations(
	declarations *[]core.Declaration,
	prefix string,
	values map[string]any,
	scope core.Scope,
	selfName string,
) {
	for name, value := range values {
		version := extractCargoVersion(value)
		declaredName, ok := cargoRegistryDeclaration(name, value)
		if !ok || declaredName == selfName {
			continue
		}
		*declarations = append(*declarations, core.Declaration{
			Name:     declaredName,
			Version:  version,
			Scope:    scope,
			Direct:   true,
			Location: prefix + "/" + url.PathEscape(name),
		})
	}
}

// cargoRegistryDeclaration returns the registry package name for a dependency.
// Local, git, workspace and named-registry sources are not registry-checkable.
func cargoRegistryDeclaration(name string, value any) (string, bool) {
	properties, ok := value.(map[string]any)
	if !ok {
		return name, true
	}
	for _, source := range []string{"git", "path", "registry", "workspace"} {
		if _, found := properties[source]; found {
			return "", false
		}
	}
	if packageName, ok := properties["package"].(string); ok && packageName != "" {
		return packageName, true
	}
	return name, true
}

// extractCargoSource returns the explicit source override for a dependency
// table value, or the zero Source for plain and workspace-inherited entries.
func extractCargoSource(value any) core.Source {
	properties, ok := value.(map[string]any)
	if !ok {
		return core.Source{}
	}
	if repo, ok := properties["git"].(string); ok {
		source := core.Source{Kind: core.SourceGit, Value: repo}
		if branch, ok := properties["branch"].(string); ok {
			source.Branch = branch
		}
		if tag, ok := properties["tag"].(string); ok {
			source.Tag = tag
		}
		if rev, ok := properties["rev"].(string); ok {
			source.Ref = rev
		}
		return source
	}
	if registry, ok := properties["registry"].(string); ok {
		return core.Source{Kind: core.SourceRegistry, Value: registry}
	}
	return core.Source{}
}

func extractCargoVersion(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case map[string]any:
		if ver, ok := v["version"].(string); ok {
			return ver
		}
	}
	return "*"
}

func isLocalCargoDep(value any) bool {
	if m, ok := value.(map[string]any); ok {
		_, hasPath := m["path"]
		return hasPath
	}
	return false
}

// cargoLockParser parses Cargo.lock files using string ops for speed.
type cargoLockParser struct{}

func (p *cargoLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	var packages []lockPackage
	var current *lockPackage
	inDependencies := false

	core.ForEachLine(text, func(line string) bool {
		// A v1 lockfile writes its root package as [root] instead of [[package]].
		if line == "[[package]]" || line == "[root]" {
			packages = append(packages, lockPackage{})
			current = &packages[len(packages)-1]
			inDependencies = false
			return true
		}
		if strings.HasPrefix(line, "[") && !inDependencies {
			// Any other table, such as [[patch.unused]] or [metadata], is not a package.
			current = nil
			return true
		}
		if current == nil {
			return true
		}

		if inDependencies {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "]") {
				inDependencies = false
			} else if entry, ok := strings.CutPrefix(trimmed, `"`); ok {
				if end := strings.IndexByte(entry, '"'); end >= 0 {
					current.dependencies = append(current.dependencies, entry[:end])
				}
			}
			return true
		}

		if v, ok := core.ExtractQuotedValue(line, "name = "); ok {
			current.name = v
		} else if v, ok := core.ExtractQuotedValue(line, "version = "); ok {
			current.version = v
		} else if v, ok := core.ExtractQuotedValue(line, "source = "); ok {
			current.source = v
		} else if v, ok := core.ExtractQuotedValue(line, "checksum = "); ok {
			current.checksum = v
		} else if rest, ok := strings.CutPrefix(line, "dependencies = ["); ok {
			if list, closed := strings.CutSuffix(strings.TrimSpace(rest), "]"); closed {
				// The whole list is on this line.
				current.dependencies = append(current.dependencies, quotedEntries(list)...)
			} else {
				current.dependencies = append(current.dependencies, quotedEntries(rest)...)
				inDependencies = true
			}
		}
		return true
	})

	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))
	for _, pkg := range packages {
		// Packages without a source are the workspace's own, not dependencies.
		if pkg.name == "" || pkg.source == "" {
			continue
		}
		integrity := ""
		if pkg.checksum != "" {
			integrity = "sha256-" + pkg.checksum
		}
		deps = append(deps, core.Dependency{
			Name:        pkg.name,
			Version:     pkg.version,
			Scope:       core.Runtime,
			Integrity:   integrity,
			Direct:      false,
			RegistryURL: extractCargoRegistryURL(pkg.source),
		})
	}

	edges, diagnostics := lockEdges(packages)
	return &core.Result{Dependencies: deps, Edges: edges, Diagnostics: diagnostics}, nil
}

// quotedEntries returns the double-quoted strings in a comma-separated list.
func quotedEntries(list string) []string {
	var entries []string
	for {
		_, rest, ok := strings.Cut(list, `"`)
		if !ok {
			return entries
		}
		entry, after, ok := strings.Cut(rest, `"`)
		if !ok {
			return entries
		}
		entries = append(entries, entry)
		list = after
	}
}

// lockPackage is one [[package]] block of a Cargo.lock.
type lockPackage struct {
	name, version, source, checksum string
	dependencies                    []string
}

func (p *lockPackage) ref() core.DependencyRef {
	return core.DependencyRef{Name: p.name, Version: p.version, RegistryURL: extractCargoRegistryURL(p.source)}
}

// lockEdges resolves each dependency entry to the one package it names. An
// entry is "name", "name version" or "name version (source)", and Cargo
// writes the longer forms only where a shorter one would be ambiguous. An
// entry that matches no package or more than one is left out and reported.
func lockEdges(packages []lockPackage) ([]core.Edge, []core.Diagnostic) {
	byName := make(map[string][]*lockPackage, len(packages))
	for i := range packages {
		byName[packages[i].name] = append(byName[packages[i].name], &packages[i])
	}

	var edges []core.Edge
	var diagnostics []core.Diagnostic
	for i := range packages {
		from := &packages[i]
		if from.name == "" {
			continue
		}
		for _, entry := range from.dependencies {
			name, version, source := splitLockEntry(entry)
			var matches []*lockPackage
			for _, candidate := range byName[name] {
				if (version == "" || candidate.version == version) && (source == "" || lockSourceWithoutCommit(candidate.source) == source) {
					matches = append(matches, candidate)
				}
			}
			if len(matches) != 1 {
				reason := "matches no package"
				if len(matches) > 1 {
					reason = "matches more than one package"
				}
				diagnostics = append(diagnostics, core.Diagnostic{
					Location: from.name + " " + from.version,
					Message:  "dependency " + strconv.Quote(entry) + " " + reason,
				})
				continue
			}
			edges = append(edges, core.Edge{From: from.ref(), To: matches[0].ref()})
		}
	}
	return edges, diagnostics
}

// lockSourceWithoutCommit drops the #<commit> fragment a git package's source carries and a
// dependency entry's source leaves out.
func lockSourceWithoutCommit(source string) string {
	before, _, _ := strings.Cut(source, "#")
	return before
}

// splitLockEntry splits a Cargo.lock dependency entry into its name, version
// and source, any of the last two of which may be absent.
func splitLockEntry(entry string) (name, version, source string) {
	name, rest, _ := strings.Cut(entry, " ")
	version, rest, _ = strings.Cut(rest, " ")
	source = strings.TrimSuffix(strings.TrimPrefix(rest, "("), ")")
	return name, version, source
}

// extractCargoRegistryURL extracts the registry URL from Cargo's source field.
// Format: "registry+https://github.com/rust-lang/crates.io-index"
func extractCargoRegistryURL(source string) string {
	if strings.HasPrefix(source, "registry+") {
		return strings.TrimPrefix(source, "registry+")
	}
	// For sparse registries: "sparse+https://index.crates.io/"
	if strings.HasPrefix(source, "sparse+") {
		return strings.TrimPrefix(source, "sparse+")
	}
	return source
}
