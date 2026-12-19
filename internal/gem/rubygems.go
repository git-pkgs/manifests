package gem

import (
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"
)

// gemDepKey identifies one locked gem file; platform is empty for the pure-Ruby gem.
type gemDepKey struct {
	name     string
	version  string
	platform string
}

// splitPlatformSuffix splits a Ruby platform suffix from a version string.
// e.g., "2.4.0-x86_64-linux" -> "2.4.0", "x86_64-linux"
// Based on Gem::Platform from RubyGems source.
func splitPlatformSuffix(version string) (string, string) {
	idx := strings.IndexByte(version, '-')
	if idx < 1 {
		return version, ""
	}

	suffix := version[idx+1:]
	if isPlatformSuffix(suffix) {
		return version[:idx], suffix
	}

	return version, ""
}

// gemPlatformPURL builds the purl of a platform gem, with qualifiers in sorted order.
func gemPlatformPURL(name, version, platform, registryURL string) string {
	parsed, err := purl.Parse(purl.BuildPURLString("gem", name, version, registryURL))
	if err != nil {
		return ""
	}
	qualifiers := parsed.Qualifiers.Map()
	qualifiers["platform"] = platform
	return purl.New(parsed.Type, parsed.Namespace, parsed.Name, parsed.Version, qualifiers).String()
}

// isPlatformSuffix checks if a string is a Ruby platform suffix.
// Platform suffixes are either cpu-os (like x86_64-linux) or
// platform-only names (like java, jruby).
func isPlatformSuffix(suffix string) bool {
	// CPU-based platforms start with arch + hyphen
	cpuPrefixes := []string{
		"x86_64-", "x86-", "x64-",
		"i386-", "i486-", "i586-", "i686-",
		"arm64-", "aarch64-", "arm-", "armv",
		"powerpc64-", "powerpc-", "ppc64-", "ppc64le-",
		"sparc-", "s390-", "s390x-",
		"universal-",
	}
	for _, prefix := range cpuPrefixes {
		if strings.HasPrefix(suffix, prefix) {
			return true
		}
	}

	// Platform-only names (no CPU prefix)
	return suffix == "java" || suffix == "jruby" ||
		suffix == "dalvik" || suffix == "dotnet"
}

func init() {
	// Gemfile and gems.rb - manifests
	core.Register("gem", core.Manifest, &gemfileParser{}, core.ExactMatch("Gemfile", "gems.rb"))

	// Gemfile.lock and gems.locked - lockfiles
	core.Register("gem", core.Lockfile, &gemfileLockParser{}, core.SuffixMatch("Gemfile.lock", "gems.locked"))

	// gemspec files - manifests
	core.Register("gem", core.Manifest, &gemspecParser{}, core.SuffixMatch(".gemspec"))
}

// gemfileParser parses Gemfile and gems.rb files.
type gemfileParser struct{}

// extractGemDecl extracts gem name and version from a gem declaration line.
// Multiple positional version constraints are joined with a comma. Keyword
// arguments are ignored.
func extractGemDecl(line string) (name, version string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "gem ") && !strings.HasPrefix(trimmed, "gem\t") {
		return "", "", false
	}

	// Find first quote
	start := strings.IndexAny(trimmed, "'\"")
	if start < 0 {
		return "", "", false
	}
	quote := trimmed[start]

	// Find end of name
	end := strings.IndexByte(trimmed[start+1:], quote)
	if end < 0 {
		return "", "", false
	}
	name = trimmed[start+1 : start+1+end]

	// Collect consecutive positional version arguments. Keyword arguments start
	// with an identifier or symbol, so their quoted values are not considered.
	rest := trimmed[start+1+end+1:]
	versions := make([]string, 0, 1)
	for {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, ",") {
			break
		}

		rest = strings.TrimSpace(rest[1:])
		if len(rest) == 0 || (rest[0] != '\'' && rest[0] != '"') {
			break
		}

		quote := rest[0]
		end := strings.IndexByte(rest[1:], quote)
		if end < 0 {
			break
		}

		versions = append(versions, rest[1:end+1])
		rest = rest[end+2:]
	}
	version = strings.Join(versions, ", ")

	return name, version, true
}

// gemGroupOptionalRegex matches Bundler's `optional: true` / `:optional => true`
// keyword argument on a `group` block.
var gemGroupOptionalRegex = regexp.MustCompile(`(?i)(?::optional\s*=>|\boptional:)\s*true\b`)

// gemInlineGroupRegex matches the `group:` / `groups:` / `:group =>` /
// `:groups =>` keyword argument on a `gem` line and captures the value
// (a symbol, string, or array).
var gemInlineGroupRegex = regexp.MustCompile(`(?i)(?::groups?\s*=>|\bgroups?:)\s*(\[[^\]]*\]|\S+)`)

// mapGroupScope maps Bundler group name symbols found in s to a scope.
// s is expected to be lower-cased. Returns false when no known group
// name is present.
func mapGroupScope(s string) (core.Scope, bool) {
	if strings.Contains(s, ":development") || strings.Contains(s, ":dev") {
		return core.Development, true
	}
	if strings.Contains(s, ":test") {
		return core.Test, true
	}
	return core.Runtime, false
}

// extractGemfileGroup extracts scope from group declaration
func extractGemfileGroup(line string) (scope core.Scope, ok bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "group ") {
		return core.Runtime, false
	}
	if !strings.HasSuffix(trimmed, " do") {
		return core.Runtime, false
	}

	lower := strings.ToLower(trimmed)
	if scope, mapped := mapGroupScope(lower); mapped {
		return scope, true
	}
	if gemGroupOptionalRegex.MatchString(lower) {
		return core.Optional, true
	}
	return core.Runtime, true
}

// extractInlineGemGroup returns the scope declared by a `group:` or `groups:`
// keyword argument on a `gem` line, if any. Bundler treats the inline form
// identically to enclosing the gem in a `group ... do` block.
func extractInlineGemGroup(line string) (core.Scope, bool) {
	m := gemInlineGroupRegex.FindStringSubmatch(line)
	if m == nil {
		return core.Runtime, false
	}
	if scope, mapped := mapGroupScope(strings.ToLower(m[1])); mapped {
		return scope, true
	}
	return core.Runtime, true
}

func (p *gemfileParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	currentScope := core.Runtime
	groupDepth := 0

	core.ForEachLine(text, func(line string) bool {
		trimmed := strings.TrimSpace(line)

		// Track group blocks
		if scope, ok := extractGemfileGroup(line); ok {
			groupDepth++
			currentScope = scope
			return true
		}

		if trimmed == "end" {
			groupDepth--
			if groupDepth == 0 {
				currentScope = core.Runtime
			}
			return true
		}

		// Parse gem declarations
		if name, version, ok := extractGemDecl(line); ok {
			scope := currentScope
			if inline, ok := extractInlineGemGroup(line); ok {
				scope = inline
			}
			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   scope,
				Direct:  true,
			})
		}
		return true
	})

	return &core.Result{Dependencies: deps}, nil
}

// gemfileLockParser parses Gemfile.lock files.
type gemfileLockParser struct{}

const gemSpecMinLen = 5 // 4 spaces + at least 1 char

// extractGemSpec extracts gem name, version and platform from "    name (version)" line
func extractGemSpec(line string) (name, version, platform string, ok bool) {
	// Must start with exactly 4 spaces (not 6 - those are sub-deps)
	if len(line) < gemSpecMinLen || line[0] != ' ' || line[1] != ' ' || line[2] != ' ' || line[3] != ' ' || line[4] == ' ' {
		return "", "", "", false
	}

	// Find the opening paren
	parenStart := strings.IndexByte(line, '(')
	if parenStart < gemSpecMinLen {
		return "", "", "", false
	}

	// Find closing paren
	parenEnd := strings.IndexByte(line[parenStart:], ')')
	if parenEnd < 0 {
		return "", "", "", false
	}

	name = strings.TrimSpace(line[4:parenStart])
	version, platform = splitPlatformSuffix(line[parenStart+1 : parenStart+parenEnd])

	return name, version, platform, true
}

// extractChecksum extracts the gem key and sha256 from a checksum line
func extractChecksum(line string) (key gemDepKey, hash string, ok bool) {
	trimmed := strings.TrimSpace(line)

	// Find paren for version
	parenStart := strings.IndexByte(trimmed, '(')
	if parenStart < 1 {
		return gemDepKey{}, "", false
	}
	parenEnd := strings.IndexByte(trimmed[parenStart:], ')')
	if parenEnd < 0 {
		return gemDepKey{}, "", false
	}

	key.name = trimmed[:parenStart-1]
	key.version, key.platform = splitPlatformSuffix(trimmed[parenStart+1 : parenStart+parenEnd])

	// Find sha256=
	_, hash, ok = strings.Cut(trimmed, "sha256=")
	if !ok {
		return gemDepKey{}, "", false
	}
	return key, hash, true
}

const sectionSource = "source"

// detectSection returns the section name if the line is a section header, or empty string otherwise.
func detectSection(trimmed string) (section string, ok bool) {
	switch trimmed {
	case "GEM", "PATH", "GIT":
		return sectionSource, true
	case "PLATFORMS":
		return "platforms", true
	case "DEPENDENCIES":
		return "dependencies", true
	case "CHECKSUMS":
		return "checksums", true
	case "BUNDLED WITH":
		return "bundled", true
	}
	return "", false
}

// collectSpec adds a gem from the specs section if not already seen.
func collectSpec(line string, source core.Source, seen map[gemDepKey]bool, keys *[]gemDepKey, deps *[]core.Dependency) {
	name, version, platform, ok := extractGemSpec(line)
	if !ok {
		return
	}
	key := gemDepKey{name, version, platform}
	if seen[key] {
		return
	}
	seen[key] = true
	dep := core.Dependency{Name: name, Version: version, Scope: core.Runtime}
	if source.Kind == core.SourceRegistry {
		dep.RegistryURL = source.Value
	} else if source.Value != "" {
		dep.Source = source
	}
	if platform != "" {
		dep.PURL = gemPlatformPURL(name, version, platform, dep.RegistryURL)
	}
	*keys = append(*keys, key)
	*deps = append(*deps, dep)
}

// collectDirectDep records a dependency name from the DEPENDENCIES section.
func collectDirectDep(trimmed string, directDeps map[string]bool) {
	name := trimmed
	if idx := strings.IndexByte(name, ' '); idx > 0 {
		name = name[:idx]
	}
	directDeps[strings.TrimSuffix(name, "!")] = true
}

// applyDirectAndChecksums marks direct deps and attaches integrity hashes.
func applyDirectAndChecksums(deps []core.Dependency, keys []gemDepKey, directDeps map[string]bool, checksums map[gemDepKey]string) {
	for i := range deps {
		deps[i].Direct = directDeps[deps[i].Name]
		deps[i].DirectKnown = len(directDeps) > 0
		if hash, ok := checksums[keys[i]]; ok {
			deps[i].Integrity = "sha256-" + hash
		}
	}
}

func (p *gemfileLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))
	checksums := make(map[gemDepKey]string)
	directDeps := make(map[string]bool)
	seen := make(map[gemDepKey]bool)
	var keys []gemDepKey

	section := ""
	var source core.Source

	core.ForEachLine(text, func(line string) bool {
		trimmed := strings.TrimSpace(line)

		if s, ok := detectSection(trimmed); ok {
			section = s
			if s == sectionSource {
				switch trimmed {
				case "GEM":
					source = core.Source{Kind: core.SourceRegistry}
				case "GIT":
					source = core.Source{Kind: core.SourceGit}
				case "PATH":
					source = core.Source{Kind: core.SourcePath}
				}
			}
			return true
		}

		if section == sectionSource {
			field, value, ok := strings.Cut(trimmed, ":")
			if !ok {
				return true
			}
			value = strings.TrimSpace(value)
			switch field {
			case "remote":
				source.Value = value
			case "revision":
				source.Ref = value
			case "branch":
				source.Branch = value
			case "tag":
				source.Tag = value
			case "specs":
				section = "specs"
			}
			return true
		}

		if section == "specs" {
			collectSpec(line, source, seen, &keys, &deps)
		}

		if section == "dependencies" && trimmed != "" {
			collectDirectDep(trimmed, directDeps)
		}

		if section == "checksums" {
			if key, hash, ok := extractChecksum(line); ok {
				checksums[key] = hash
			}
		}
		return true
	})

	applyDirectAndChecksums(deps, keys, directDeps, checksums)

	return &core.Result{Dependencies: deps}, nil
}

// gemspecParser parses .gemspec files.
type gemspecParser struct{}

var (
	gemspecLicenseRegex      = regexp.MustCompile(`(?m)\.license\s*=\s*["']([^"']+)["']`)
	gemspecLicensesRegex     = regexp.MustCompile(`(?s)\.licenses\s*=\s*\[([^\]]*)\]`)
	rubyQuotedRegex          = regexp.MustCompile(`["']([^"']+)["']`)
	gemspecExtensionsRegex   = regexp.MustCompile(`(?m)^[\t ]*\w+\.extensions[\t ]*(?:=|\+=|<<)[\t ]*(\[(?:\s*` + rubyScriptLiteral + `\s*,?)*\s*\]|%w\[[^\]\\]*\]|%w\([^\)\\]*\)|` + rubyScriptLiteral + `)[\t ]*(?:#.*)?\r?$`)
	gemspecScriptStringRegex = regexp.MustCompile(rubyScriptLiteral)
)

const rubyScriptLiteral = `(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')`

func gemspecScripts(text string) map[string][]string {
	var scripts map[string][]string
	for _, match := range gemspecExtensionsRegex.FindAllStringSubmatch(text, -1) {
		value := match[1]
		if strings.HasPrefix(value, "%w") {
			core.AddScript(&scripts, "extensions", strings.Fields(value[len("%w["):len(value)-1])...)
			continue
		}
		for _, literal := range gemspecScriptStringRegex.FindAllString(value, -1) {
			core.AddScript(&scripts, "extensions", literal[1:len(literal)-1])
		}
	}
	return scripts
}

// extractGemspecAttr extracts a string literal from lines like `s.name = "foo"`
// or `spec.version = 'foo'`. Returns empty when the RHS is not a string literal
// (e.g. a constant reference).
func extractGemspecAttr(line, attr string) (string, bool) {
	idx := strings.Index(line, "."+attr)
	if idx < 0 {
		return "", false
	}
	rest := strings.TrimSpace(line[idx+len(attr)+1:])
	if !strings.HasPrefix(rest, "=") {
		return "", false
	}
	rest = strings.TrimSpace(rest[1:])
	if len(rest) == 0 || (rest[0] != '"' && rest[0] != '\'') {
		return "", false
	}
	quote := rest[0]
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return "", false
	}
	return rest[1 : end+1], true
}

// Ruby version constraints can be a list, an array or Gem::Requirement.new arguments.
var rubyVersionAssignment = regexp.MustCompile(`^\s*\w+\.required_ruby_version\s*=\s*([^#;]*)`)
var rubyVersionLiteral = regexp.MustCompile(`"[^"]*"|'[^']*'`)

func gemspecRubyVersion(line string) (string, bool) {
	match := rubyVersionAssignment.FindStringSubmatch(line)
	if match == nil {
		return "", false
	}
	values := rubyVersionLiteral.FindAllString(match[1], -1)
	for i, value := range values {
		values[i] = value[1 : len(value)-1]
	}
	return strings.Join(values, ", "), len(values) > 0
}

// extractGemspecDep extracts dependency from add_dependency or add_development_dependency line
func extractGemspecDep(line string) (name, version string, isDev bool, ok bool) {
	// Look for .add_dependency, .add_runtime_dependency, or .add_development_dependency
	var idx int
	if idx = strings.Index(line, ".add_development_dependency"); idx >= 0 {
		isDev = true
		idx += len(".add_development_dependency")
	} else if idx = strings.Index(line, ".add_runtime_dependency"); idx >= 0 {
		idx += len(".add_runtime_dependency")
	} else if idx = strings.Index(line, ".add_dependency"); idx >= 0 {
		idx += len(".add_dependency")
	} else {
		return "", "", false, false
	}

	rest := line[idx:]

	// Find opening paren or quote
	start := strings.IndexAny(rest, "('\"")
	if start < 0 {
		return "", "", false, false
	}

	// Skip paren if present
	if rest[start] == '(' {
		rest = rest[start+1:]
		start = strings.IndexAny(rest, "'\"")
		if start < 0 {
			return "", "", false, false
		}
	}

	quote := rest[start]
	end := strings.IndexByte(rest[start+1:], quote)
	if end < 0 {
		return "", "", false, false
	}
	name = rest[start+1 : start+1+end]

	// Look for version
	rest = rest[start+1+end+1:]
	if idx := strings.IndexByte(rest, ','); idx >= 0 {
		rest = rest[idx+1:]
		vstart := strings.IndexAny(rest, "'\"")
		if vstart >= 0 {
			vquote := rest[vstart]
			vend := strings.IndexByte(rest[vstart+1:], vquote)
			if vend >= 0 {
				version = rest[vstart+1 : vstart+1+vend]
			}
		}
	}

	return name, version, isDev, true
}

func (p *gemspecParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	var requirements []core.Requirement
	var selfName, selfVersion string
	core.ForEachLine(text, func(line string) bool {
		if v, ok := gemspecRubyVersion(line); ok {
			requirements = append(requirements, core.Requirement{Kind: core.RequirementRuntime, Name: "ruby", Constraint: v})
		}
		if selfName == "" {
			if v, ok := extractGemspecAttr(line, "name"); ok {
				selfName = v
			}
		}
		if selfVersion == "" {
			if v, ok := extractGemspecAttr(line, "version"); ok {
				selfVersion = v
			}
		}
		if name, version, isDev, ok := extractGemspecDep(line); ok {
			scope := core.Runtime
			if isDev {
				scope = core.Development
			}
			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   scope,
				Direct:  true,
			})
		}
		return true
	})

	var licenses []string
	if match := gemspecLicenseRegex.FindStringSubmatch(text); match != nil {
		licenses = append(licenses, match[1])
	}
	if match := gemspecLicensesRegex.FindStringSubmatch(text); match != nil {
		for _, value := range rubyQuotedRegex.FindAllStringSubmatch(match[1], -1) {
			licenses = append(licenses, value[1])
		}
	}

	return &core.Result{
		Name:         selfName,
		Version:      selfVersion,
		Licenses:     licenses,
		Requirements: requirements,
		Scripts:      gemspecScripts(text),
		Dependencies: deps,
	}, nil
}
