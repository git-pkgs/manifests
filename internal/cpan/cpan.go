package cpan

import (
	"encoding/json"
	"fmt"
	"github.com/git-pkgs/manifests/internal/core"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const perlPackage = "perl"

func init() {
	core.Register("cpan", core.Manifest, &cpanfileParser{}, core.ExactMatch("cpanfile"))
	core.Register("cpan", core.Lockfile, &cpanfileSnapshotParser{}, core.ExactMatch("cpanfile.snapshot"))
	core.Register("cpan", core.Manifest, &makefilePLParser{}, core.ExactMatch("Makefile.PL"))
	core.Register("cpan", core.Manifest, &buildPLParser{}, core.ExactMatch("Build.PL"))
	core.Register("cpan", core.Manifest, &distIniParser{}, core.ExactMatch("dist.ini"))
	core.Register("cpan", core.Manifest, &metaJSONParser{}, core.ExactMatch("META.json"))
	core.Register("cpan", core.Manifest, &metaYMLParser{}, core.ExactMatch("META.yml"))
}

// cpanfileParser parses cpanfile files.
type cpanfileParser struct{}

// extractCpanRequires parses requires 'Name', 'version'; or requires 'Name';
func extractCpanRequires(line string) (name, version string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "requires ") {
		return "", "", false
	}

	rest := trimmed[9:] // len("requires ")

	// Find first quote
	start := strings.IndexAny(rest, "'\"")
	if start < 0 {
		return "", "", false
	}
	quote := rest[start]

	// Find end of name
	end := strings.IndexByte(rest[start+1:], quote)
	if end < 0 {
		return "", "", false
	}
	name = rest[start+1 : start+1+end]

	// Look for version after comma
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

	return name, version, true
}

func (p *cpanfileParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	core.ForEachLine(text, func(line string) bool {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) == 0 || trimmed[0] == '#' {
			return true
		}

		if name, version, ok := extractCpanRequires(line); ok {
			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   core.Runtime,
				Direct:  true,
			})
		}
		return true
	})

	return &core.Result{Dependencies: deps}, nil
}

// cpanfileSnapshotParser parses cpanfile.snapshot files.
type cpanfileSnapshotParser struct{}

// extractCpanProvides parses "      Module::Name version" lines
func extractCpanProvides(line string) (name, version string, ok bool) {
	// Must start with 6 spaces
	if len(line) < 7 || line[0] != ' ' || line[1] != ' ' || line[2] != ' ' ||
		line[3] != ' ' || line[4] != ' ' || line[5] != ' ' || line[6] == ' ' {
		return "", "", false
	}

	// Parse "Module::Name version"
	rest := line[6:]
	idx := strings.IndexByte(rest, ' ')
	if idx < 0 {
		return "", "", false
	}

	name = rest[:idx]
	version = strings.TrimSpace(rest[idx+1:])

	if version == "undef" {
		version = ""
	}

	return name, version, true
}

func (p *cpanfileSnapshotParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	inDistribution := false
	inProvides := false

	core.ForEachLine(text, func(line string) bool {
		if line == "" || (len(line) > 0 && line[0] == '#') {
			return true
		}

		if line == "DISTRIBUTIONS" {
			inDistribution = true
			return true
		}

		if !inDistribution {
			return true
		}

		// Distribution entry (2 spaces, not 4)
		if len(line) >= 2 && line[0] == ' ' && line[1] == ' ' && (len(line) < 3 || line[2] != ' ') {
			inProvides = false
			return true
		}

		// Check for provides: section
		if strings.TrimSpace(line) == "provides:" {
			inProvides = true
			return true
		}

		// Other subsections (4 spaces, not 6) end provides
		if len(line) >= 4 && line[0] == ' ' && line[1] == ' ' && line[2] == ' ' && line[3] == ' ' &&
			(len(line) < 5 || line[4] != ' ') {
			trimmed := strings.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[len(trimmed)-1] == ':' {
				inProvides = false
			}
			return true
		}

		if inProvides {
			if name, version, ok := extractCpanProvides(line); ok {
				deps = append(deps, core.Dependency{
					Name:    name,
					Version: version,
					Scope:   core.Runtime,
					Direct:  false,
				})
			}
		}
		return true
	})

	return &core.Result{Dependencies: deps}, nil
}

// perlSection is a section of Makefile.PL or Build.PL and the scope of its modules.
type perlSection struct {
	name  string
	scope core.Scope
}

// makefilePLParser parses Makefile.PL files.
type makefilePLParser struct{}

var (
	// Match: 'Module::Name' => 'version' or 'Module::Name' => version
	perlDepRegex = regexp.MustCompile(`['"]([A-Za-z][A-Za-z0-9:_]*)['"]?\s*=>\s*['"]?([^'",\s}]*)['"]?`)
)

func (p *makefilePLParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	text := string(content)
	seen := make(map[string]bool)

	// A module in several sections gets its scope and version from the first one.
	sections := []perlSection{
		{"PREREQ_PM", core.Runtime},
		{"CONFIGURE_REQUIRES", core.Build},
		{"BUILD_REQUIRES", core.Build},
		{"TEST_REQUIRES", core.Test},
	}

	for _, section := range sections {
		deps = append(deps, parsePerlHashSection(text, section.name, section.scope, seen)...)
	}

	return &core.Result{Dependencies: deps}, nil
}

// buildPLParser parses Build.PL files.
type buildPLParser struct{}

func (p *buildPLParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	text := string(content)
	seen := make(map[string]bool)

	// A module in several sections gets its scope and version from the first one.
	sections := []perlSection{
		{"requires", core.Runtime},
		{"configure_requires", core.Build},
		{"build_requires", core.Build},
		{"test_requires", core.Test},
	}

	for _, section := range sections {
		deps = append(deps, parsePerlHashSection(text, section.name, section.scope, seen)...)
	}

	return &core.Result{Dependencies: deps}, nil
}

// isAlphaUnderscore checks if a byte is a letter or underscore
func isAlphaUnderscore(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

// parsePerlHashSection extracts deps from a Perl hash section like: section => { 'Mod' => 'ver', ... }
func parsePerlHashSection(text, section string, scope core.Scope, seen map[string]bool) []core.Dependency {
	var deps []core.Dependency

	// Find the section - must be at word boundary (not part of longer name like configure_requires)
	searchStart := 0
	idx := -1
	for {
		pos := strings.Index(text[searchStart:], section)
		if pos == -1 {
			break
		}
		pos += searchStart

		// Check if this is a word boundary match
		validStart := pos == 0 || !isAlphaUnderscore(text[pos-1])
		validEnd := pos+len(section) >= len(text) || !isAlphaUnderscore(text[pos+len(section)])

		if validStart && validEnd {
			idx = pos
			break
		}
		searchStart = pos + 1
	}

	if idx == -1 {
		return nil
	}

	// Find the opening brace
	braceStart := strings.Index(text[idx:], "{")
	if braceStart == -1 {
		return nil
	}

	// Find matching closing brace
	start := idx + braceStart + 1
	braceCount := 1
	braceEnd := -1
	for i := start; i < len(text) && braceCount > 0; i++ {
		switch text[i] {
		case '{':
			braceCount++
		case '}':
			braceCount--
			if braceCount == 0 {
				braceEnd = i
			}
		}
	}

	if braceEnd == -1 {
		return nil
	}

	sectionContent := text[start:braceEnd]

	for _, match := range perlDepRegex.FindAllStringSubmatch(sectionContent, -1) {
		name := match[1]
		version := match[2]

		// Skip perl itself and common non-module entries
		if name == perlPackage || seen[name] {
			continue
		}
		seen[name] = true

		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   scope,
			Direct:  true,
		})
	}

	return deps
}

// distIniParser parses dist.ini files (Dist::Zilla).
type distIniParser struct{}

func (p *distIniParser) Parse(filename string, content []byte) (*core.Result, error) {
	// dist.ini uses [AutoPrereqs] to auto-detect dependencies
	// We can't extract deps directly without running Perl
	// Return empty for now - this is mainly for file identification
	return &core.Result{}, nil
}

// metaJSONParser parses META.json files.
type metaJSONParser struct{}

type metaJSON struct {
	Name    string                                  `json:"name"`
	Version string                                  `json:"version"`
	Prereqs map[string]map[string]map[string]string `json:"prereqs"`
}

func (p *metaJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var meta metaJSON
	if err := json.Unmarshal(content, &meta); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	seen := make(map[string]bool)

	// A module in several sections gets its scope and version from the first one.
	for _, section := range metaJSONSections(meta.Prereqs) {
		mods := meta.Prereqs[section.phase][section.relation]
		for _, name := range slices.Sorted(maps.Keys(mods)) {
			if name == perlPackage || seen[name] {
				continue
			}
			seen[name] = true

			deps = append(deps, core.Dependency{
				Name:    name,
				Version: mods[name],
				Scope:   section.scope(),
				Direct:  true,
			})
		}
	}

	return &core.Result{Name: meta.Name, Version: meta.Version, Dependencies: deps}, nil
}

// metaJSONSection is a list of modules in the prereqs of META.json.
type metaJSONSection struct {
	phase, relation string
}

// metaJSONSections returns the sections of prereqs in the order they are read: first what the
// phases require, then what they recommend and suggest, and custom phases last.
func metaJSONSections(prereqs map[string]map[string]map[string]string) []metaJSONSection {
	relations := []string{"requires", "recommends", "suggests"}

	var sections []metaJSONSection
	for _, relation := range relations {
		for _, phase := range []string{"runtime", "configure", "build", "test", "develop"} {
			sections = append(sections, metaJSONSection{phase, relation})
		}
	}
	for _, phase := range slices.Sorted(maps.Keys(prereqs)) {
		for _, relation := range keysInOrder(prereqs[phase], relations...) {
			section := metaJSONSection{phase, relation}
			if relation == "conflicts" || slices.Contains(sections, section) { // conflicts are versions that don't work
				continue
			}
			sections = append(sections, section)
		}
	}
	return sections
}

func (s metaJSONSection) scope() core.Scope {
	switch s.phase {
	case "runtime":
		if s.relation == "requires" {
			return core.Runtime
		}
		return core.Optional
	case "configure", "build":
		return core.Build
	case "test":
		return core.Test
	default: // develop, and custom phases such as x_Dist_Zilla, which CPAN clients don't install
		return core.Development
	}
}

// keysInOrder returns the keys of m: those in first, in that order, then the others sorted.
func keysInOrder[V any](m map[string]V, first ...string) []string {
	keys := make([]string, 0, len(m))
	for _, key := range first {
		if _, ok := m[key]; ok {
			keys = append(keys, key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(first, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// metaYMLParser parses META.yml files.
type metaYMLParser struct{}

type metaYML struct {
	Name              string         `yaml:"name"`
	Version           any            `yaml:"version"`
	Requires          map[string]any `yaml:"requires"`
	BuildRequires     map[string]any `yaml:"build_requires"`
	ConfigureRequires map[string]any `yaml:"configure_requires"`
	TestRequires      map[string]any `yaml:"test_requires"`
	Recommends        map[string]any `yaml:"recommends"`
}

func (p *metaYMLParser) Parse(filename string, content []byte) (*core.Result, error) {
	var meta metaYML
	if err := yaml.Unmarshal(content, &meta); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	seen := make(map[string]bool)

	// A module in several sections gets its scope and version from the first one.
	sections := []struct {
		mods  map[string]any
		scope core.Scope
	}{
		{meta.Requires, core.Runtime},
		{meta.ConfigureRequires, core.Build},
		{meta.BuildRequires, core.Build},
		{meta.TestRequires, core.Test},
		{meta.Recommends, core.Optional},
	}

	for _, section := range sections {
		for _, name := range slices.Sorted(maps.Keys(section.mods)) {
			ver := section.mods[name]
			if name == perlPackage || seen[name] {
				continue
			}
			seen[name] = true

			version := ""
			switch v := ver.(type) {
			case string:
				version = v
			case int:
				version = "0"
			case float64:
				version = "0"
			}

			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   section.scope,
				Direct:  true,
			})
		}
	}

	version := ""
	if meta.Version != nil {
		version = fmt.Sprintf("%v", meta.Version)
	}
	return &core.Result{Name: meta.Name, Version: version, Dependencies: deps}, nil
}
