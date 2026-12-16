package maven

import (
	"net/url"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// Gradle names extra catalogs like gradle/test-libs.versions.toml.
	core.Register("maven", core.Manifest, &gradleCatalogParser{}, core.SuffixMatch(".versions.toml"))
}

type gradleCatalogParser struct{}

func (p *gradleCatalogParser) Parse(filename string, content []byte) (*core.Result, error) {
	var catalog struct {
		Versions  map[string]any `toml:"versions"`
		Libraries map[string]any `toml:"libraries"`
		Plugins   map[string]any `toml:"plugins"`
	}
	metadata, err := toml.Decode(string(content), &catalog)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	var declarations []core.Declaration
	// Dotted entries only have longer keys, so emit each alias at its first key.
	seen := make(map[[2]string]bool)
	for _, key := range metadata.Keys() {
		if len(key) < 2 || seen[[2]string{key[0], key[1]}] {
			continue
		}
		seen[[2]string{key[0], key[1]}] = true
		alias := key[1]
		switch key[0] {
		case "libraries":
			name, version := catalogLibrary(catalog.Libraries[alias], catalog.Versions)
			appendCatalogDeclaration(&declarations, "libraries/"+url.PathEscape(alias), name, version, core.Runtime)
		case "plugins":
			name, version := catalogPlugin(catalog.Plugins[alias], catalog.Versions)
			appendCatalogDeclaration(&declarations, "plugins/"+url.PathEscape(alias), name, version, core.Build)
		}
	}
	return &core.Result{Declarations: declarations}, nil
}

func appendCatalogDeclaration(declarations *[]core.Declaration, location, name, version string, scope core.Scope) {
	group, artifact, ok := strings.Cut(name, ":")
	if !ok || group == "" || artifact == "" || strings.Contains(artifact, ":") {
		return
	}
	*declarations = append(*declarations, core.Declaration{
		Name:     name,
		Version:  version,
		Scope:    scope,
		Direct:   true,
		Location: location,
	})
}

// catalogLibrary reads "group:artifact:version" or a table with module or group and name.
func catalogLibrary(value any, versions map[string]any) (string, string) {
	switch entry := value.(type) {
	case string:
		parts := strings.Split(strings.TrimSpace(entry), ":")
		if len(parts) == 3 {
			return parts[0] + ":" + parts[1], parts[2]
		}
		return strings.Join(parts, ":"), ""
	case map[string]any:
		name, _ := entry["module"].(string)
		if name == "" {
			group, _ := entry["group"].(string)
			artifact, _ := entry["name"].(string)
			name = group + ":" + artifact
		}
		return strings.TrimSpace(name), catalogVersion(entry["version"], versions)
	}
	return "", ""
}

// catalogPlugin reads "id:version" or a table with id, named by its Gradle plugin marker artifact.
func catalogPlugin(value any, versions map[string]any) (string, string) {
	var id, version string
	switch entry := value.(type) {
	case string:
		id, version, _ = strings.Cut(strings.TrimSpace(entry), ":")
	case map[string]any:
		id, _ = entry["id"].(string)
		version = catalogVersion(entry["version"], versions)
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", ""
	}
	return id + ":" + id + ".gradle.plugin", version
}

// catalogVersion resolves a version string, a ref into [versions] or a rich version table.
func catalogVersion(value any, versions map[string]any) string {
	switch version := value.(type) {
	case string:
		return strings.TrimSpace(version)
	case map[string]any:
		if ref, ok := version["ref"].(string); ok {
			// A [versions] entry cannot itself be a ref.
			return catalogVersion(versions[ref], nil)
		}
		// strictly overrides require, which overrides prefer.
		for _, field := range []string{"strictly", "require", "prefer"} {
			if v, ok := version[field].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}
