package npm

import (
	"github.com/git-pkgs/manifests/internal/core"
	"strings"
)

func init() {
	// shrinkwrap.yaml is the pnpm 1 and 2 name for the same lockfile.
	core.Register("npm", core.Lockfile, &pnpmLockParser{}, core.ExactMatch("pnpm-lock.yaml", "shrinkwrap.yaml"))
}

// extractPnpmPackageKey extracts package key from "  /name/ver:" or "  '@scope/name@ver':" lines
// indented by exactly indent spaces.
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
	// v5 format starts with /, scoped v6+ starts with @,
	// non-scoped v6+ (e.g. "acorn@5.7.4") must contain @ as version separator
	if len(key) == 0 || (key[0] != '/' && key[0] != '@' && !strings.Contains(key, "@")) {
		return "", false
	}
	return key, true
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
func buildDependency(deps []core.Dependency, state pnpmPackageState) []core.Dependency {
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
			deps = buildDependency(deps, state)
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
			deps = buildDependency(deps, state)
			state = pnpmPackageState{key: key}
			return true
		}
		// A host-prefixed key such as github.com/user/repo/sha takes its name and version from fields.
		if core.LeadingSpaces(line) == indent && strings.HasSuffix(line, ":") {
			deps = buildDependency(deps, state)
			state = pnpmPackageState{key: strings.TrimSpace(line[:len(line)-1]), hosted: true}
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
	deps = buildDependency(deps, state)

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
			// Check if this is v5 style (@scope/name/version)
			if nextSlash := strings.Index(afterScope, "/"); nextSlash > 0 {
				return "@" + rest[:slashIdx+1+nextSlash], trimPnpmPeerSuffix(afterScope[nextSlash+1:])
			}
			// Check for v6+ style (@scope/name@version)
			if atIdx := strings.Index(afterScope, "@"); atIdx > 0 {
				return "@" + rest[:slashIdx+1+atIdx], afterScope[atIdx+1:]
			}
		}
	} else {
		// Non-scoped package
		// v5 style: name/version
		if slashIdx := strings.Index(key, "/"); slashIdx > 0 {
			return key[:slashIdx], trimPnpmPeerSuffix(key[slashIdx+1:])
		}
		// v6+ style: name@version
		if atIdx := strings.LastIndex(key, "@"); atIdx > 0 {
			return key[:atIdx], key[atIdx+1:]
		}
	}

	return "", ""
}

// trimPnpmPeerSuffix drops the peer suffix of v5 keys (1.0.0_peer@1) and shrinkwrap keys (1.0.0/peer@1).
func trimPnpmPeerSuffix(version string) string {
	if idx := strings.IndexAny(version, "_/"); idx > 0 {
		return version[:idx]
	}
	return version
}
