package maven

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// Ivy-style lists such as Liferay's dependencies.properties or devel-dependencies.properties.
	core.Register("maven", core.Manifest, &dependenciesPropertiesParser{},
		core.AnyMatch(core.ExactMatch("dependencies.properties"), core.SuffixMatch("-dependencies.properties")))
}

type dependenciesPropertiesParser struct{}

func (p *dependenciesPropertiesParser) Parse(filename string, content []byte) (*core.Result, error) {
	scope := dependenciesPropertiesScope(filename)
	var deps []core.Dependency
	var declarations []core.Declaration
	declared := make(map[string]int)
	seen := make(map[string]bool)
	for _, entry := range readProperties(string(content)) {
		name, version, ok := dependenciesPropertiesEntry(entry.key, entry.value)
		if !ok {
			continue
		}
		declaration := core.Declaration{
			Name:     name,
			Version:  version,
			Scope:    scope,
			Direct:   true,
			Location: url.PathEscape(entry.key),
		}
		// A repeated key replaces the earlier value, as java.util.Properties does.
		if i, ok := declared[entry.key]; ok {
			declarations[i] = declaration
		} else {
			declared[entry.key] = len(declarations)
			declarations = append(declarations, declaration)
		}
	}
	for _, declaration := range declarations {
		if seen[declaration.Name] {
			continue
		}
		seen[declaration.Name] = true
		deps = append(deps, core.Dependency{
			Name:    declaration.Name,
			Version: declaration.Version,
			Scope:   declaration.Scope,
			Direct:  true,
		})
	}
	return &core.Result{Dependencies: deps, Declarations: declarations}, nil
}

// dependenciesPropertiesEntry reads key=group:artifact:version[:classifier] or group:artifact=version.
func dependenciesPropertiesEntry(key, value string) (string, string, bool) {
	if parts := strings.Split(value, ":"); len(parts) == 3 || len(parts) == 4 {
		if validCoordinate(parts...) {
			return parts[0] + ":" + parts[1], parts[2], true
		}
		return "", "", false
	}
	parts := strings.Split(key, ":")
	if len(parts) != 2 || strings.Contains(value, ":") || !validCoordinate(parts[0], parts[1], value) {
		return "", "", false
	}
	return parts[0] + ":" + parts[1], value, true
}

func validCoordinate(parts ...string) bool {
	for _, part := range parts {
		if part == "" || strings.ContainsAny(part, " \t") {
			return false
		}
	}
	return true
}

func dependenciesPropertiesScope(filename string) core.Scope {
	base := filename[strings.LastIndexAny(filename, `/\`)+1:]
	prefix, _ := strings.CutSuffix(base, "-dependencies.properties")
	switch strings.ToLower(prefix) {
	case "test", "tests":
		return core.Test
	case "dev", "devel", "development":
		return core.Development
	case "build":
		return core.Build
	case "optional":
		return core.Optional
	}
	return core.Runtime
}

type propertiesEntry struct {
	key, value string
}

// readProperties reads Java properties split at the first unescaped '=', since Ivy-style keys contain ':'.
func readProperties(content string) []propertiesEntry {
	var entries []propertiesEntry
	var logical strings.Builder
	continuing := false
	core.ForEachLine(content, func(line string) bool {
		if continuing {
			line = strings.TrimLeft(line, " \t\f")
		} else {
			line = strings.TrimLeft(line, " \t\f")
			if line == "" || line[0] == '#' || line[0] == '!' {
				return true
			}
		}
		// An odd run of trailing backslashes continues the line.
		trailing := len(line) - len(strings.TrimRight(line, `\`))
		continuing = trailing%2 == 1
		if continuing {
			line = line[:len(line)-1]
		}
		logical.WriteString(line)
		if continuing {
			return true
		}
		if key, value, ok := splitProperty(logical.String()); ok {
			entries = append(entries, propertiesEntry{key: key, value: value})
		}
		logical.Reset()
		return true
	})
	if continuing {
		if key, value, ok := splitProperty(logical.String()); ok {
			entries = append(entries, propertiesEntry{key: key, value: value})
		}
	}
	return entries
}

func splitProperty(line string) (string, string, bool) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '=':
			key := strings.TrimSpace(unescapeProperty(line[:i]))
			value := unescapeProperty(strings.TrimSpace(line[i+1:]))
			// Trailing notes such as "5.0.0-rc16 # bad version" are common, and coordinates never contain spaces.
			for _, marker := range []string{" #", "\t#"} {
				if j := strings.Index(value, marker); j >= 0 {
					value = value[:j]
				}
			}
			return key, strings.TrimSpace(value), key != ""
		}
	}
	return "", "", false
}

func unescapeProperty(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 't':
			out.WriteByte('\t')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 'f':
			out.WriteByte('\f')
		case 'u':
			if i+4 < len(s) {
				if r, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					out.WriteRune(rune(r))
					i += 4
					continue
				}
			}
			out.WriteByte('u')
		default:
			out.WriteByte(s[i])
		}
	}
	return out.String()
}
