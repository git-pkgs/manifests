// Package fpm parses Fortran Package Manager manifests.
package fpm

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("fpm", core.Manifest, parser{}, core.ExactMatch("fpm.toml"))
}

type parser struct{}

type target struct {
	Dependencies map[string]any
}

func (parser) Parse(filename string, content []byte) (*core.Result, error) {
	var doc struct {
		Name, Version, License    string
		Dependencies              map[string]any
		DevDependencies           map[string]any `toml:"dev-dependencies"`
		Features                  map[string]map[string]any
		Executable, Example, Test []target
	}
	if err := toml.Unmarshal(content, &doc); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	result := &core.Result{Name: doc.Name}
	// fpm also accepts a filename here. Do not read it as a version.
	if v := doc.Version; v != "" && v[0] >= '0' && v[0] <= '9' {
		result.Version = v
	}
	if doc.License != "" {
		result.Licenses = []string{doc.License}
	}
	addDependencies(result, "dependencies", core.Runtime, doc.Dependencies, "")
	addDependencies(result, "dev-dependencies", core.Development, doc.DevDependencies, "")
	for _, group := range []struct {
		name    string
		scope   core.Scope
		targets []target
	}{
		{"executable", core.Runtime, doc.Executable},
		{"example", core.Development, doc.Example},
		{"test", core.Test, doc.Test},
	} {
		for i, target := range group.targets {
			location := fmt.Sprintf("%s/%d/dependencies", group.name, i)
			addDependencies(result, location, group.scope, target.Dependencies, "")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(doc.Features)) {
		addFeature(result, "features/"+url.PathEscape(name), doc.Features[name])
	}
	return result, nil
}

// A feature may further restrict its dependencies to a platform or compiler.
// Keep the feature path instead of selecting a profile for the host.
func addFeature(result *core.Result, path string, feature map[string]any) {
	marker := strings.ReplaceAll(path, "/", ".")
	for _, key := range slices.Sorted(maps.Keys(feature)) {
		location := path + "/" + url.PathEscape(key)
		table, _ := feature[key].(map[string]any)
		switch key {
		case "dependencies":
			addDependencies(result, location, core.Optional, table, marker)
		case "dev-dependencies":
			addDependencies(result, location, core.Development, table, marker)
		case "executable":
			addFeatureTargets(result, location, core.Optional, feature[key], marker)
		case "example":
			addFeatureTargets(result, location, core.Development, feature[key], marker)
		case "test":
			addFeatureTargets(result, location, core.Test, feature[key], marker)
		default:
			if table != nil {
				addFeature(result, location, table)
			}
		}
	}
}

// TOML arrays of tables and inline arrays decode to different slice types.
// Keep the original indices for declaration locations.
func addFeatureTargets(result *core.Result, section string, scope core.Scope, value any, marker string) {
	add := func(i int, target map[string]any) {
		deps, _ := target["dependencies"].(map[string]any)
		location := fmt.Sprintf("%s/%d/dependencies", section, i)
		addDependencies(result, location, scope, deps, marker)
	}
	switch targets := value.(type) {
	case []map[string]any:
		for i, target := range targets {
			add(i, target)
		}
	case []any:
		for i, target := range targets {
			if table, ok := target.(map[string]any); ok {
				add(i, table)
			}
		}
	}
}

func addDependencies(result *core.Result, section string, scope core.Scope, deps map[string]any, marker string) {
	for _, name := range slices.Sorted(maps.Keys(deps)) {
		dep := core.Dependency{Name: name, Scope: scope, Direct: true, DirectKnown: true, Marker: marker}
		switch value := deps[name].(type) {
		case string:
			// Built-in metapackages such as openmp use a literal "*".
			dep.Version = value
		case map[string]any:
			get := func(key string) string {
				s, _ := value[key].(string)
				return s
			}
			dep.Version = get("v")
			dep.Extras = features(value["features"])
			switch {
			case get("git") != "":
				dep.Source = core.Source{
					Kind: core.SourceGit, Value: get("git"),
					Branch: get("branch"), Tag: get("tag"), Ref: get("rev"),
				}
			case get("path") != "":
				dep.Source = core.Source{Kind: core.SourcePath, Value: get("path")}
			case get("namespace") != "":
				dep.Source = core.Source{Kind: core.SourceRegistry, Value: get("namespace")}
			}
		default:
			continue
		}
		result.Dependencies = append(result.Dependencies, dep)
		result.Declarations = append(result.Declarations, core.Declaration{
			Name: name, Version: dep.Version, Scope: scope, Direct: true, Source: dep.Source,
			Extras: dep.Extras, Marker: marker, Location: section + "/" + url.PathEscape(name),
		})
	}
}

// fpm accepts a single feature name or a list of names.
func features(value any) []string {
	switch names := value.(type) {
	case string:
		return []string{names}
	case []any:
		var out []string
		for _, name := range names {
			if s, ok := name.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
