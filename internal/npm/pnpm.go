package npm

import (
	"net/url"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"go.yaml.in/yaml/v3"
)

func init() {
	// shrinkwrap.yaml is the pnpm 1 and 2 name for the same lockfile.
	core.Register("npm", core.Lockfile, &pnpmLockParser{}, core.ExactMatch("pnpm-lock.yaml", "shrinkwrap.yaml"))
}

// extractPnpmPackageKey extracts package key from "  /name/ver:" or "  '@scope/name@ver':" lines
// indented by exactly indent spaces. Host-prefixed and local keys are returned too.
func extractPnpmPackageKey(line string, indent int) (string, bool) {
	// Must start with exactly indent spaces so nested keys (peerDependenciesMeta etc) are skipped
	if indent == 0 || len(line) < indent+2 || core.LeadingSpaces(line) != indent {
		return "", false
	}
	// Must end with colon
	if line[len(line)-1] != ':' {
		return "", false
	}
	key := line[indent : len(line)-1]
	// Remove surrounding quotes if present
	if len(key) >= 2 && (key[0] == '\'' || key[0] == '"') {
		key = key[1 : len(key)-1]
	}
	if len(key) == 0 {
		return "", false
	}
	return key, true
}

// isPnpmHostedKey reports whether key is host-prefixed like github.com/user/repo/sha rather than name@version.
func isPnpmHostedKey(key string) bool {
	if key[0] == '/' || key[0] == '@' {
		return false
	}
	atIdx := strings.IndexByte(key, '@')
	slashIdx := strings.IndexByte(key, '/')
	return atIdx < 0 || (slashIdx >= 0 && slashIdx < atIdx)
}

// isPnpmLocalKey reports whether key points at a local tarball or directory, written as
// file:path in pnpm 5 and as name@file:path in pnpm 6 and later.
func isPnpmLocalKey(key string) bool {
	if strings.HasPrefix(key, "file:") || strings.HasPrefix(key, "link:") {
		return true
	}
	_, version := parsePnpmPackageKey(key)
	return strings.HasPrefix(version, "file:") || strings.HasPrefix(version, "link:")
}

// extractPnpmIntegrity extracts sha hash from "integrity: shaXXX" pattern
func extractPnpmIntegrity(line string) (string, bool) {
	idx := strings.Index(line, "integrity: sha")
	if idx < 0 {
		return "", false
	}
	start := idx + len("integrity: ")
	// Find end of hash (space or end of line or closing brace)
	rest := line[start:]
	end := strings.IndexAny(rest, " ,}")
	if end < 0 {
		return rest, true
	}
	return rest[:end], true
}

// extractPnpmTarball extracts tarball URL from "tarball: <url>" pattern
func extractPnpmTarball(line string) (string, bool) {
	// Check for "tarball:" pattern (v6+ format)
	if idx := strings.Index(line, "tarball:"); idx >= 0 {
		rest := strings.TrimSpace(line[idx+8:])
		// An inline resolution such as {tarball: https://...} ends at its brace.
		if end := strings.IndexAny(rest, ",}"); end >= 0 {
			rest = strings.TrimSpace(rest[:end])
		}
		// Remove surrounding quotes if present
		if len(rest) >= 2 && (rest[0] == '\'' || rest[0] == '"') {
			rest = rest[1 : len(rest)-1]
		}
		if strings.HasPrefix(rest, "http") {
			return rest, true
		}
	}
	return "", false
}

// pnpmLockParser parses pnpm-lock.yaml and legacy shrinkwrap.yaml files using regex for speed.
type pnpmLockParser struct{}

// pnpmPackageState tracks the current package being parsed within the packages section.
type pnpmPackageState struct {
	key       string
	integrity string
	tarball   string
	dev       bool
	// commit and repo come from a git resolution.
	commit           string
	repo             string
	resolutionIndent int
	// hosted marks a key such as github.com/user/repo/sha, named by its name and version fields.
	hosted      bool
	name        string
	version     string
	fieldIndent int
}

// buildDependency converts the current package state into a Dependency and appends it to deps.
// Returns the original slice unchanged if the key doesn't parse to a valid package.
func buildDependency(deps []core.Dependency, state pnpmPackageState, packages map[string]int) []core.Dependency {
	if state.key == "" {
		return deps
	}
	name, version := state.name, state.version
	if !state.hosted {
		var keyVersion string
		name, keyVersion = parsePnpmPackageKey(state.key)
		// A Git or tarball key such as a@git+ssh://... has the package version only in its
		// optional version field, while any other key's own version wins over that field.
		if !strings.Contains(keyVersion, ":") {
			version = keyVersion
		}
	}
	if name == "" {
		return deps
	}
	scope := core.Runtime
	if state.dev {
		scope = core.Development
	}
	packages[strings.TrimPrefix(state.key, "/")] = len(deps)
	dep := core.Dependency{
		Name:      name,
		Version:   version,
		Scope:     scope,
		Direct:    false,
		Integrity: state.integrity,
	}
	if repo, ok := npmLockCommitRepo(state.repo); ok && state.commit != "" {
		setNpmLockSource(&dep, repo+"#"+state.commit)
	} else if state.tarball != "" {
		setNpmLockSource(&dep, state.tarball)
	}
	return append(deps, dep)
}

// updatePnpmResolution reads commit and repo from an inline or block resolution, so a
// dependency named repo elsewhere in the package is not mistaken for one.
func updatePnpmResolution(state *pnpmPackageState, line string) {
	trimmed := strings.TrimSpace(line)
	spaces := core.LeadingSpaces(line)
	var fields string
	switch {
	case strings.HasPrefix(trimmed, "resolution:"):
		fields = strings.TrimSpace(trimmed[len("resolution:"):])
		state.resolutionIndent = 0
		if fields == "" {
			state.resolutionIndent = spaces
			return
		}
		fields = strings.TrimSuffix(strings.TrimPrefix(fields, "{"), "}")
	case state.resolutionIndent > 0 && spaces > state.resolutionIndent:
		fields = trimmed
	default:
		state.resolutionIndent = 0
		return
	}
	for _, field := range strings.Split(fields, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(field), ":")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `'"`)
		switch key {
		case "commit":
			state.commit = value
		case "repo":
			state.repo = value
		}
	}
}

// updatePackageState checks a line for integrity, tarball, or dev metadata and updates state accordingly.
func updatePackageState(state *pnpmPackageState, line string) {
	if integrity, ok := extractPnpmIntegrity(line); ok {
		state.integrity = integrity
	}
	if tarball, ok := extractPnpmTarball(line); ok {
		state.tarball = tarball
	}
	if strings.Contains(line, "dev: true") {
		state.dev = true
	}
}

// updatePackageFields reads the name and version fields of a package, which only
// host-prefixed, Git and tarball packages write.
func updatePackageFields(state *pnpmPackageState, line string, indent int) {
	spaces := core.LeadingSpaces(line)
	if state.fieldIndent == 0 && spaces > indent && strings.TrimSpace(line) != "" {
		state.fieldIndent = spaces
	}
	if spaces != state.fieldIndent {
		return
	}
	field, value, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok {
		return
	}
	value = strings.Trim(strings.TrimSpace(value), `'"`)
	switch field {
	case "name":
		state.name = value
	case "version":
		state.version = value
	}
}

// isTopLevelKey returns true if the line starts a new top-level YAML key (not indented).
func isTopLevelKey(line string) bool {
	return len(line) > 0 && line[0] != ' ' && line[0] != '\n'
}

func (p *pnpmLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	packages := make(map[string]int)
	inPackages := false
	indent := 0
	var state pnpmPackageState
	var snapshots pnpmSnapshotScanner
	localPackages := 0

	core.ForEachLine(text, func(line string) bool {
		if line == "packages:" {
			inPackages = true
			indent = 0
			snapshots.active = false
			return true
		}

		if line == "snapshots:" {
			if inPackages {
				deps = buildDependency(deps, state, packages)
				inPackages = false
				state = pnpmPackageState{}
			}
			snapshots = pnpmSnapshotScanner{active: true, seen: true, edges: snapshots.edges}
			return true
		}
		if snapshots.active {
			if isTopLevelKey(line) && !core.IsYAMLComment(line) {
				snapshots.active = false
			} else {
				snapshots.scan(line, packages)
				return true
			}
		}

		// Comment-only lines carry no data and must not set the indent or end the section
		if inPackages && core.IsYAMLComment(line) {
			return true
		}

		// End of packages section (new top-level key)
		if inPackages && isTopLevelKey(line) {
			deps = buildDependency(deps, state, packages)
			inPackages = false
			state = pnpmPackageState{}
			return true
		}

		if !inPackages {
			return true
		}

		// The first indented line sets the indent width of package keys
		if indent == 0 && strings.TrimSpace(line) != "" {
			indent = core.LeadingSpaces(line)
		}

		// Package key line
		if key, ok := extractPnpmPackageKey(line, indent); ok {
			deps = buildDependency(deps, state, packages)
			switch {
			case isPnpmLocalKey(key):
				// Local packages are not reported, but they stay in the graph as negative
				// nodes so the packages they depend on keep the scope of whoever lists them.
				packages[strings.TrimPrefix(key, "/")] = -(localPackages + 1)
				localPackages++
				state = pnpmPackageState{}
			case !isPnpmHostedKey(key):
				state = pnpmPackageState{key: key}
			default:
				// A host-prefixed key such as github.com/user/repo/sha takes its name and version from fields.
				state = pnpmPackageState{key: key, hosted: true}
			}
			return true
		}
		// Collect metadata within a package block
		if state.key != "" {
			updatePackageFields(&state, line, indent)
			updatePnpmResolution(&state, line)
			updatePackageState(&state, line)
		}
		return true
	})

	// Flush the last package
	deps = buildDependency(deps, state, packages)

	roots := pnpmRequests(text, packages, deps)
	if snapshots.seen {
		markPnpmDevOnly(deps, snapshots.edges, roots)
	}
	return &core.Result{Dependencies: deps}, nil
}

// pnpmSnapshotScanner reads the dependency edges of a v9 snapshots section, where pnpm no
// longer writes dev: true on a package.
type pnpmSnapshotScanner struct {
	active, seen bool
	indent       int
	source       int
	hasSource    bool
	groupIndent  int
	inGroup      bool
	edges        map[int][]int
}

func (s *pnpmSnapshotScanner) scan(line string, packages map[string]int) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || core.IsYAMLComment(line) {
		return
	}
	spaces := core.LeadingSpaces(line)
	if s.indent == 0 {
		s.indent = spaces
	}
	switch {
	case spaces == s.indent:
		s.hasSource, s.inGroup = false, false
		if key, ok := extractPnpmPackageKey(line, s.indent); ok {
			if index, found := pnpmPackageIndex(packages, strings.TrimPrefix(key, "/")); found {
				s.source, s.hasSource = index, true
			}
		}
	case s.hasSource && spaces > s.indent:
		if !s.inGroup || spaces <= s.groupIndent {
			s.inGroup = trimmed == "dependencies:" || trimmed == "optionalDependencies:"
			s.groupIndent = spaces
			return
		}
		name, value, ok := strings.Cut(trimmed, ": ")
		name, value = strings.Trim(name, `'"`), strings.Trim(strings.TrimSpace(value), `'"`)
		if !ok {
			return
		}
		target, found := pnpmPackageIndex(packages, name+"@"+value)
		if !found {
			// An alias carries the resolved name in the version.
			target, found = pnpmPackageIndex(packages, strings.TrimPrefix(value, "/"))
		}
		if found {
			if s.edges == nil {
				s.edges = make(map[int][]int)
			}
			s.edges[s.source] = append(s.edges[s.source], target)
		}
	}
}

// markPnpmDevOnly sets Development on a package that only devDependencies reach, directly or
// through other packages. One that any runtime or optional dependency reaches stays runtime.
func markPnpmDevOnly(deps []core.Dependency, edges map[int][]int, local pnpmExtraRoots) {
	devRoots, runtimeRoots := local.dev, local.runtime
	for i := range deps {
		for _, request := range deps[i].Requests {
			if request.Scope == core.Development {
				devRoots = append(devRoots, i)
			} else {
				runtimeRoots = append(runtimeRoots, i)
			}
		}
	}
	reach := func(roots []int) map[int]bool {
		seen := make(map[int]bool)
		stack := append([]int(nil), roots...)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[i] {
				continue
			}
			seen[i] = true
			stack = append(stack, edges[i]...)
		}
		return seen
	}
	dev, runtime := reach(devRoots), reach(runtimeRoots)
	for i := range deps {
		if dev[i] && !runtime[i] && deps[i].Scope == core.Runtime {
			deps[i].Scope = core.Development
		}
	}
}

// parsePnpmPackageKey parses a pnpm package key like "/@scope/name/1.0.0" or "@scope/name@1.0.0"
func parsePnpmPackageKey(key string) (name, version string) {
	key = strings.TrimPrefix(key, "/")
	// v6+ peer suffixes such as (react@18.2.0) follow the version.
	if parenIdx := strings.IndexByte(key, '('); parenIdx >= 0 {
		key = key[:parenIdx]
	}

	// Format varies by lockfile version:
	// v5: /@scope/name/1.0.0 or /name/1.0.0
	// v6+: @scope/name@1.0.0 or name@1.0.0

	// Handle scoped packages
	if strings.HasPrefix(key, "@") {
		// Find the second @ (version separator) or second / (v5 style)
		rest := key[1:] // skip first @
		if slashIdx := strings.Index(rest, "/"); slashIdx > 0 {
			afterScope := rest[slashIdx+1:]
			if name, version, ok := splitPnpmNameVersion(afterScope); ok {
				return "@" + rest[:slashIdx+1] + name, version
			}
		}
	} else if name, version, ok := splitPnpmNameVersion(key); ok {
		return name, version
	}

	return "", ""
}

// splitPnpmNameVersion splits name@version (v6+) or name/version (v5), whichever separator comes first.
func splitPnpmNameVersion(key string) (name, version string, ok bool) {
	atIdx := strings.IndexByte(key, '@')
	slashIdx := strings.IndexByte(key, '/')
	// A v6+ version may be a URL or path that contains /.
	if atIdx > 0 && (slashIdx < 0 || atIdx < slashIdx) {
		return key[:atIdx], key[atIdx+1:], true
	}
	if slashIdx > 0 {
		return key[:slashIdx], trimPnpmPeerSuffix(key[slashIdx+1:]), true
	}
	return "", "", false
}

// trimPnpmPeerSuffix drops the peer suffix of v5 keys (1.0.0_peer@1) and shrinkwrap keys (1.0.0/peer@1).
func trimPnpmPeerSuffix(version string) string {
	if idx := strings.IndexAny(version, "_/"); idx > 0 {
		return version[:idx]
	}
	return version
}

// pnpmExtraRoots holds the packages an importer lists without a request: local file: and link:
// packages and entries with an empty specifier, split by whether a devDependencies group or
// another group lists them.
type pnpmExtraRoots struct{ dev, runtime []int }

// Decode only importer groups. Packages and snapshots stay in the line scanner.
func pnpmRequests(text string, packages map[string]int, deps []core.Dependency) pnpmExtraRoots {
	var local pnpmExtraRoots
	var block strings.Builder
	keep := false
	core.ForEachLine(text, func(line string) bool {
		if isTopLevelKey(line) && !core.IsYAMLComment(line) && strings.TrimSpace(line) != "" {
			key, _, _ := strings.Cut(line, ":")
			switch key {
			case "importers", "dependencies", "devDependencies", "optionalDependencies":
				keep = true
			case "packages", "snapshots":
				return false
			default:
				keep = false
			}
		}
		if keep {
			block.WriteString(line)
			block.WriteByte('\n')
		}
		return true
	})
	var document yaml.Node
	if block.Len() == 0 || yaml.Unmarshal([]byte(block.String()), &document) != nil {
		return local
	}
	root := yamlMapping(&document)
	importers := yamlValue(root, "importers")
	if importers == nil {
		addPnpmRequests(packages, deps, ".", root, &local)
		return local
	}
	if importers.Kind != yaml.MappingNode {
		return local
	}
	for i := 0; i < len(importers.Content); i += 2 {
		addPnpmRequests(packages, deps, yamlScalar(importers.Content[i]), importers.Content[i+1], &local)
	}
	return local
}

func addPnpmRequests(packages map[string]int, deps []core.Dependency, importer string, groups *yaml.Node, local *pnpmExtraRoots) {
	if importer == "" || groups == nil || groups.Kind != yaml.MappingNode {
		return
	}
	for j := 0; j < len(groups.Content); j += 2 {
		groupName := yamlScalar(groups.Content[j])
		var scope core.Scope
		switch groupName {
		case "dependencies":
			scope = core.Runtime
		case "devDependencies":
			scope = core.Development
		case "optionalDependencies":
			scope = core.Optional
		default:
			continue
		}
		group := groups.Content[j+1]
		if group.Kind != yaml.MappingNode {
			continue
		}
		prefix := "importers/" + url.PathEscape(importer) + "/" + groupName + "/"
		for i := 0; i < len(group.Content); i += 2 {
			name := yamlScalar(group.Content[i])
			entry := group.Content[i+1]
			spec := yamlValue(entry, "specifier")
			selected := yamlValue(entry, "version")
			constraint, version := yamlScalar(spec), yamlScalar(selected)
			if name == "" || version == "" || selected.Tag == "!!null" {
				continue
			}
			// An entry with an empty specifier adds no request but still roots the scope walk.
			unrequested := constraint == "" || spec.Tag == "!!null"
			index, ok := pnpmPackageIndex(packages, name+"@"+version)
			if !ok {
				// Catalog aliases carry the resolved name only in the version.
				index, ok = pnpmPackageIndex(packages, strings.TrimPrefix(version, "/"))
			}
			if ok && (index < 0 || unrequested) {
				if scope == core.Development {
					local.dev = append(local.dev, index)
				} else {
					local.runtime = append(local.runtime, index)
				}
			} else if ok {
				deps[index].Requests = append(deps[index].Requests, core.DependencyRequest{
					Name: name, Constraint: constraint, Importer: importer, Scope: scope, Location: prefix + url.PathEscape(name),
				})
			}
		}
	}
}

func pnpmPackageIndex(packages map[string]int, key string) (int, bool) {
	index, ok := packages[key]
	if !ok {
		// v9 stores peer contexts on snapshots, v6 on package keys.
		if base, _, found := strings.Cut(key, "("); found {
			index, ok = packages[base]
		}
	}
	return index, ok
}
