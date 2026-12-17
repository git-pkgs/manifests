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

// isPnpmLocalKey reports whether key points at a local tarball or directory.
func isPnpmLocalKey(key string) bool {
	return strings.HasPrefix(key, "file:") || strings.HasPrefix(key, "link:")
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
	// hosted marks a key such as github.com/user/repo/sha, named by its name and version fields.
	hosted      bool
	name        string
	version     string
	fieldIndent int
}

// buildDependency converts the current package state into a Dependency and appends it to deps.
// Returns the original slice unchanged if the key doesn't parse to a valid package.
func buildDependency(deps []core.Dependency, state pnpmPackageState, requests map[string][]core.DependencyRequest) []core.Dependency {
	if state.key == "" {
		return deps
	}
	name, version := state.name, state.version
	if !state.hosted {
		name, version = parsePnpmPackageKey(state.key)
	}
	if name == "" {
		return deps
	}
	scope := core.Runtime
	if state.dev {
		scope = core.Development
	}
	return append(deps, core.Dependency{
		Name:        name,
		Version:     version,
		Scope:       scope,
		Direct:      false,
		Requests:    requests[strings.TrimPrefix(state.key, "/")],
		Integrity:   state.integrity,
		RegistryURL: state.tarball,
	})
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

// updateHostedPackageFields reads the name and version fields of a host-prefixed package.
func updateHostedPackageFields(state *pnpmPackageState, line string, indent int) {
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

	requests := pnpmRequests(text)
	inPackages := false
	indent := 0
	var state pnpmPackageState

	core.ForEachLine(text, func(line string) bool {
		if line == "packages:" {
			inPackages = true
			indent = 0
			return true
		}

		// Comment-only lines carry no data and must not set the indent or end the section
		if inPackages && core.IsYAMLComment(line) {
			return true
		}

		// End of packages section (new top-level key)
		if inPackages && isTopLevelKey(line) {
			deps = buildDependency(deps, state, requests)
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
			deps = buildDependency(deps, state, requests)
			switch {
			case isPnpmLocalKey(key):
				// Local packages are not reported.
				state = pnpmPackageState{}
			case !isPnpmHostedKey(key):
				state = pnpmPackageState{key: key}
			default:
				// A host-prefixed key such as github.com/user/repo/sha takes its name and version from fields.
				state = pnpmPackageState{key: key, hosted: true}
			}
			return true
		}
		if state.hosted {
			updateHostedPackageFields(&state, line, indent)
		}

		// Collect metadata within a package block
		if state.key != "" {
			updatePackageState(&state, line)
		}
		return true
	})

	// Flush the last package
	deps = buildDependency(deps, state, requests)

	return &core.Result{Dependencies: deps}, nil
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

// pnpmRequests decodes just the importer block, leaving the much larger
// packages and snapshots sections to the line scanner.
func pnpmRequests(text string) map[string][]core.DependencyRequest {
	if !strings.HasPrefix(text, "importers:") {
		_, rest, found := strings.Cut(text, "\nimporters:")
		if !found {
			return nil
		}
		text = rest
	} else {
		text = strings.TrimPrefix(text, "importers:")
	}
	var block strings.Builder
	core.ForEachLine(text, func(line string) bool {
		if isTopLevelKey(line) && !core.IsYAMLComment(line) && strings.TrimSpace(line) != "" {
			return false
		}
		block.WriteString(line)
		block.WriteByte('\n')
		return true
	})
	var document yaml.Node
	if yaml.Unmarshal([]byte(block.String()), &document) != nil {
		return nil
	}
	importers := yamlMapping(&document)
	if importers == nil {
		return nil
	}
	requests := make(map[string][]core.DependencyRequest)
	for i := 0; i < len(importers.Content); i += 2 {
		importer := yamlScalar(importers.Content[i])
		groups := importers.Content[i+1]
		if importer == "" || groups.Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j < len(groups.Content); j += 2 {
			group := yamlScalar(groups.Content[j])
			switch group {
			case "dependencies", "devDependencies", "optionalDependencies":
				prefix := "importers/" + url.PathEscape(importer) + "/" + group + "/"
				addPnpmRequests(requests, prefix, groups.Content[j+1])
			}
		}
	}
	return requests
}

func addPnpmRequests(requests map[string][]core.DependencyRequest, prefix string, group *yaml.Node) {
	if group.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i < len(group.Content); i += 2 {
		name := yamlScalar(group.Content[i])
		entry := group.Content[i+1]
		spec := yamlValue(entry, "specifier")
		selected := yamlValue(entry, "version")
		constraint, version := yamlScalar(spec), yamlScalar(selected)
		if name == "" || constraint == "" || version == "" || spec.Tag == "!!null" || selected.Tag == "!!null" {
			continue
		}
		key := name + "@" + version
		if strings.HasPrefix(constraint, "npm:") {
			key = version
		}
		// v9 stores peer contexts on snapshots, not on the package itself.
		key, _, _ = strings.Cut(key, "(")
		requests[key] = append(requests[key], core.DependencyRequest{
			Name: name, Constraint: constraint, Location: prefix + url.PathEscape(name),
		})
	}
}
