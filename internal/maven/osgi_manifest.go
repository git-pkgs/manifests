package maven

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// META-INF/MANIFEST.MF - OSGi bundle manifest, as in Eclipse plug-in projects
	core.Register("maven", core.Manifest, &osgiManifestParser{}, core.CustomMatch(osgiManifestMatcher))
}

// osgiManifestMatcher matches MANIFEST.MF inside a META-INF directory.
func osgiManifestMatcher(filename string) bool {
	slashed := filepath.ToSlash(filename)
	return path.Base(slashed) == "MANIFEST.MF" && path.Base(path.Dir(slashed)) == "META-INF"
}

// osgiSystemBundle names the framework itself rather than a bundle.
const osgiSystemBundle = "system.bundle"

type osgiManifestParser struct{}

// Parse reads only the bundle-level Require-Bundle and Fragment-Host headers of an OSGi
// bundle's main section. Import-Package names Java packages, not bundles, so it is not read.
func (p *osgiManifestParser) Parse(filename string, content []byte) (*core.Result, error) {
	headers := readManifestMainSection(string(content))
	symbolicName, _ := osgiClauseParts(headers["bundle-symbolicname"])
	if !isOSGiSymbolicName(symbolicName) {
		// A plain JAR manifest has no bundle identity or bundle dependencies.
		return &core.Result{}, nil
	}

	var declarations []core.Declaration
	for _, header := range []string{"Require-Bundle", "Fragment-Host"} {
		for _, clause := range splitOSGi(headers[strings.ToLower(header)], ',') {
			name, params := osgiClauseParts(clause)
			if name == osgiSystemBundle || !isOSGiSymbolicName(name) {
				continue
			}
			scope := core.Runtime
			if params["resolution:"] == "optional" {
				scope = core.Optional
			}
			declarations = append(declarations, core.Declaration{
				Name:     name,
				Version:  params["bundle-version"],
				Scope:    scope,
				Direct:   true,
				NoPURL:   true,
				Location: header,
			})
		}
	}

	var deps []core.Dependency
	seen := make(map[string]bool)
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
			NoPURL:  true,
		})
	}
	return &core.Result{
		Name:         symbolicName,
		Version:      strings.TrimSpace(headers["bundle-version"]),
		Dependencies: deps,
		Declarations: declarations,
	}, nil
}

// readManifestMainSection reads the headers before the first blank line, keyed by lower-cased
// name. A line starting with a space continues the previous one and a repeated header keeps
// its last value, as java.util.jar.Manifest does.
func readManifestMainSection(content string) map[string]string {
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	headers := make(map[string]string)
	var name string
	var value strings.Builder
	flush := func() {
		if name != "" {
			headers[name] = value.String()
		}
		name = ""
		value.Reset()
	}
	for _, line := range strings.Split(content, "\n") {
		if line == "" {
			break
		}
		if rest, ok := strings.CutPrefix(line, " "); ok {
			if name != "" {
				value.WriteString(rest)
			}
			continue
		}
		flush()
		key, val, ok := strings.Cut(line, ":")
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			continue
		}
		name = strings.ToLower(key)
		value.WriteString(strings.TrimPrefix(val, " "))
	}
	flush()
	return headers
}

// osgiClauseParts splits name;attr=value;directive:=value, keying directives with a trailing
// colon and dropping an attribute's :type.
func osgiClauseParts(clause string) (string, map[string]string) {
	parts := splitOSGi(clause, ';')
	if len(parts) == 0 {
		return "", nil
	}
	params := make(map[string]string)
	for _, part := range parts[1:] {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if !strings.HasSuffix(key, ":") {
			key, _, _ = strings.Cut(key, ":")
		}
		params[strings.ToLower(key)] = unquoteOSGi(strings.TrimSpace(value))
	}
	return parts[0], params
}

// splitOSGi splits on sep outside double quotes and trims each part, dropping empty ones.
func splitOSGi(value string, sep byte) []string {
	var parts []string
	inQuotes, start := false, 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			if inQuotes {
				i++
			}
		case '"':
			inQuotes = !inQuotes
		case sep:
			if !inQuotes {
				if part := strings.TrimSpace(value[start:i]); part != "" {
					parts = append(parts, part)
				}
				start = i + 1
			}
		}
	}
	if part := strings.TrimSpace(value[start:]); part != "" {
		parts = append(parts, part)
	}
	return parts
}

func unquoteOSGi(value string) string {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return value
	}
	value = value[1 : len(value)-1]
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) {
			i++
		}
		out.WriteByte(value[i])
	}
	return strings.TrimSpace(out.String())
}

// isOSGiSymbolicName reports whether name is token(.token)* with OSGi token characters.
func isOSGiSymbolicName(name string) bool {
	if name == "" {
		return false
	}
	for _, token := range strings.Split(name, ".") {
		if token == "" {
			return false
		}
		for _, r := range token {
			if !isOSGiTokenChar(r) {
				return false
			}
		}
	}
	return true
}

func isOSGiTokenChar(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-'
}
