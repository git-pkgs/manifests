package npm

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// Yarn 2 wrote .pnp.js; pnpEnableInlining: false moves the state to .pnp.data.json.
	core.Register("npm", core.Lockfile, &yarnPnpParser{}, core.ExactMatch(".pnp.cjs", ".pnp.js", ".pnp.data.json"))
}

// yarnPnpParser reads the package registry that Yarn Plug'n'Play embeds in .pnp.cjs.
type yarnPnpParser struct{}

// pnpStateMarkers precede the serialized state in each .pnp.cjs layout, newest first.
var pnpStateMarkers = []struct {
	marker  string
	literal bool
}{
	{"RAW_RUNTIME_STATE =", true},             // Yarn 3.3 and later
	{"hydrateRuntimeState(JSON.parse(", true}, // Yarn 3.2
	{"return hydrateRuntimeState(", false},    // Yarn 2 to 3.1, a plain object literal
}

var errPnpUnterminated = errors.New("unterminated runtime state")

func (p *yarnPnpParser) Parse(filename string, content []byte) (*core.Result, error) {
	state, err := extractPnpState(content)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	if state == nil {
		// A .pnp.cjs that loads .pnp.data.json carries no state of its own.
		return &core.Result{}, nil
	}
	var data struct {
		PackageRegistryData [][2]json.RawMessage `json:"packageRegistryData"`
	}
	if err := json.Unmarshal(state, &data); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	packages, err := decodePnpRegistry(data.PackageRegistryData)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	return &core.Result{Dependencies: pnpDependencies(packages)}, nil
}

// extractPnpState returns the JSON runtime state of a .pnp.cjs or .pnp.data.json file.
func extractPnpState(content []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(content)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return trimmed, nil
	}
	for _, m := range pnpStateMarkers {
		idx := bytes.Index(content, []byte(m.marker))
		if idx < 0 {
			continue
		}
		rest := bytes.TrimLeft(content[idx+len(m.marker):], " \t\r\n")
		if m.literal && len(rest) > 0 && rest[0] == '\'' {
			return unquotePnpString(rest[1:])
		}
		if !m.literal && len(rest) > 0 && rest[0] == '{' {
			return pnpObjectLiteral(rest)
		}
	}
	return nil, nil
}

// unquotePnpString decodes a single-quoted JS string up to its closing quote.
func unquotePnpString(s []byte) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			return out, nil
		case '\\':
			i++
			if i == len(s) {
				return nil, errPnpUnterminated
			}
			// A backslash before a line break continues the string.
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			if s[i] != '\n' && s[i] != '\r' {
				out = append(out, s[i])
			}
		default:
			out = append(out, s[i])
		}
	}
	return nil, errPnpUnterminated
}

// pnpObjectLiteral returns the object literal at the start of s as JSON, dropping trailing commas.
func pnpObjectLiteral(s []byte) ([]byte, error) {
	out := make([]byte, 0, len(s))
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			out = append(out, c)
			if c == '\\' && i+1 < len(s) {
				i++
				out = append(out, s[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return append(out, c), nil
			}
		case ',':
			// Yarn 2 and 3.0 leave a comma after the last member.
			if next := bytes.TrimLeft(s[i+1:], " \t\r\n"); len(next) > 0 && (next[0] == '}' || next[0] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return nil, errPnpUnterminated
}

// pnpPackage is one locator of the registry with the locators it depends on.
type pnpPackage struct {
	name, reference string
	dependencies    [][2]string
}

// decodePnpRegistry flattens [name, [[reference, info], ...]] entries; the root has a null name.
func decodePnpRegistry(registry [][2]json.RawMessage) ([]pnpPackage, error) {
	var packages []pnpPackage
	for _, entry := range registry {
		var name *string
		if err := json.Unmarshal(entry[0], &name); err != nil {
			return nil, err
		}
		var references [][2]json.RawMessage
		if err := json.Unmarshal(entry[1], &references); err != nil {
			return nil, err
		}
		for _, ref := range references {
			var reference *string
			if err := json.Unmarshal(ref[0], &reference); err != nil {
				return nil, err
			}
			var info struct {
				PackageDependencies [][2]json.RawMessage `json:"packageDependencies"`
			}
			if err := json.Unmarshal(ref[1], &info); err != nil {
				return nil, err
			}
			pkg := pnpPackage{}
			if name != nil {
				pkg.name = *name
			}
			if reference != nil {
				pkg.reference = *reference
			}
			for _, dep := range info.PackageDependencies {
				depName, depRef, ok := decodePnpDependency(dep)
				if ok {
					pkg.dependencies = append(pkg.dependencies, [2]string{depName, depRef})
				}
			}
			packages = append(packages, pkg)
		}
	}
	return packages, nil
}

// decodePnpDependency reads [name, reference] or the alias form [name, [package, reference]].
func decodePnpDependency(dep [2]json.RawMessage) (string, string, bool) {
	var name string
	if err := json.Unmarshal(dep[0], &name); err != nil {
		return "", "", false
	}
	var reference string
	if err := json.Unmarshal(dep[1], &reference); err == nil {
		// An unmet peer dependency is null, which decodes to "" without an error.
		return name, reference, reference != ""
	}
	var alias [2]string
	if err := json.Unmarshal(dep[1], &alias); err == nil && alias[0] != "" {
		return alias[0], alias[1], true
	}
	return "", "", false
}

// pnpDependencies reports each package once and marks those a workspace depends on as direct.
func pnpDependencies(packages []pnpPackage) []core.Dependency {
	direct := make(map[[2]string]bool)
	for _, pkg := range packages {
		if pkg.name != "" && !strings.HasPrefix(stripPnpVirtual(pkg.reference), "workspace:") {
			continue
		}
		for _, dep := range pkg.dependencies {
			direct[[2]string{dep[0], stripPnpVirtual(dep[1])}] = true
		}
	}
	seen := make(map[[2]string]bool)
	var deps []core.Dependency
	for _, pkg := range packages {
		reference := stripPnpVirtual(pkg.reference)
		key := [2]string{pkg.name, reference}
		if pkg.name == "" || seen[key] {
			continue
		}
		dep, ok := pnpDependency(pkg.name, reference)
		if !ok {
			continue
		}
		seen[key] = true
		dep.Direct = direct[key]
		dep.DirectKnown = len(direct) > 0
		deps = append(deps, dep)
	}
	return deps
}

// stripPnpVirtual drops the virtual:<hash># prefix Yarn adds for peer dependency instances.
func stripPnpVirtual(reference string) string {
	if rest, ok := strings.CutPrefix(reference, "virtual:"); ok {
		if _, base, found := strings.Cut(rest, "#"); found {
			return base
		}
	}
	return reference
}

// pnpDependency builds a dependency from a locator reference, skipping local packages.
func pnpDependency(name, reference string) (core.Dependency, bool) {
	dep := core.Dependency{Name: name, Scope: core.Runtime}
	switch {
	case strings.HasPrefix(reference, "npm:"):
		dep.Version, _, _ = strings.Cut(strings.TrimPrefix(reference, "npm:"), "::")
		return dep, dep.Version != ""
	case strings.HasPrefix(reference, "patch:"):
		// patch:name@npm%3A1.0.0#file::params resolves to the patched package.
		source, _, _ := strings.Cut(strings.TrimPrefix(reference, "patch:"), "#")
		if decoded, err := url.PathUnescape(source); err == nil {
			source = decoded
		}
		_, inner := parseNPMSpec(source)
		return pnpDependency(name, inner)
	case strings.HasPrefix(reference, "workspace:"), strings.HasPrefix(reference, "link:"),
		strings.HasPrefix(reference, "portal:"), strings.HasPrefix(reference, "file:"),
		strings.HasPrefix(reference, "exec:"):
		return dep, false
	}
	repo, fragment, _ := strings.Cut(reference, "#")
	if commit := pnpCommit(fragment); commit != "" {
		dep.Source = core.Source{Kind: core.SourceGit, Value: repo, Ref: commit}
		return dep, true
	}
	if strings.HasPrefix(reference, "http://") || strings.HasPrefix(reference, "https://") {
		dep.Source = core.Source{Kind: core.SourceURL, Value: reference}
		return dep, true
	}
	return dep, false
}

// pnpCommit returns the commit=<sha> parameter of a git locator fragment.
func pnpCommit(fragment string) string {
	for _, param := range strings.Split(fragment, "&") {
		if commit, ok := strings.CutPrefix(param, "commit="); ok {
			return commit
		}
	}
	return ""
}
