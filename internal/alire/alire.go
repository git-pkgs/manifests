// Package alire parses Alire crate manifests (alire.toml).
package alire

import (
	"net/url"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("alire", core.Manifest, &alireParser{}, core.ExactMatch("alire.toml"))
}

type alireParser struct{}

func (p *alireParser) Parse(filename string, content []byte) (*core.Result, error) {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	result := &core.Result{}
	result.Name, _ = document["name"].(string)
	result.Version, _ = document["version"].(string)
	result.Licenses = stringOrList(document["licenses"])

	pins := readPins(document["pins"])
	locations := make(map[string]int)
	for _, declared := range readDependencies(document["depends-on"], "") {
		source := pins[declared.name].source
		result.Dependencies = append(result.Dependencies, core.Dependency{
			Name:    declared.name,
			Version: declared.constraint,
			Scope:   core.Runtime,
			Direct:  true,
			Marker:  declared.marker,
			Source:  source,
		})
		result.Declarations = append(result.Declarations, core.Declaration{
			Name:     declared.name,
			Version:  declared.constraint,
			Scope:    core.Runtime,
			Direct:   true,
			Marker:   declared.marker,
			Location: core.NextLocation(locations, "depends-on/"+url.PathEscape(declared.name)),
			Source:   source,
		})
	}

	names := make([]string, 0, len(pins))
	for name := range pins {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		result.Replacements = append(result.Replacements, core.Replacement{
			Name:               name,
			ReplacementVersion: pins[name].version,
			Source:             pins[name].source,
			Location:           "pins/" + url.PathEscape(name),
		})
	}
	return result, nil
}

type alireDependency struct {
	name       string
	constraint string
	marker     string
}

// readDependencies reads keys in sorted order and array elements in source order.
func readDependencies(value any, marker string) []alireDependency {
	var found []alireDependency
	switch typed := value.(type) {
	case []map[string]any:
		for _, table := range typed {
			found = append(found, readDependencies(table, marker)...)
		}
	case []any:
		for _, item := range typed {
			found = append(found, readDependencies(item, marker)...)
		}
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if variable, ok := caseVariable(key); ok {
				found = append(found, readCases(typed[key], variable, marker)...)
				continue
			}
			if constraint, ok := typed[key].(string); ok && key != "" {
				found = append(found, alireDependency{name: key, constraint: constraint, marker: marker})
			}
		}
	}
	return found
}

func readCases(value any, variable, marker string) []alireDependency {
	cases, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	labels := make([]string, 0, len(cases))
	for label := range cases {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	var found []alireDependency
	for _, label := range labels {
		condition := variable + "=" + label
		if marker != "" {
			condition = marker + " and " + condition
		}
		found = append(found, readDependencies(cases[label], condition)...)
	}
	return found
}

func caseVariable(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, "case(")
	if !ok || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	variable := strings.TrimSpace(strings.TrimSuffix(rest, ")"))
	return variable, variable != ""
}

func readPins(value any) map[string]alirePin {
	pins := make(map[string]alirePin)
	var tables []map[string]any
	switch typed := value.(type) {
	case []map[string]any:
		tables = typed
	case []any:
		for _, item := range typed {
			if table, ok := item.(map[string]any); ok {
				tables = append(tables, table)
			}
		}
	case map[string]any:
		tables = []map[string]any{typed}
	}
	for _, table := range tables {
		for name, entry := range table {
			fields, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			if pin, ok := readPin(fields); ok {
				pins[name] = pin
			}
		}
	}
	return pins
}

type alirePin struct {
	source  core.Source
	version string
}

func readPin(fields map[string]any) (alirePin, bool) {
	text := func(key string) string {
		value, _ := fields[key].(string)
		return value
	}
	switch {
	case text("path") != "":
		return alirePin{source: core.Source{Kind: core.SourcePath, Value: text("path")}}, true
	case text("url") != "":
		return alirePin{source: core.Source{
			Kind:   core.SourceGit,
			Value:  text("url"),
			Branch: text("branch"),
			Ref:    text("commit"),
			Rel:    text("subdir"),
		}}, true
	case text("version") != "":
		return alirePin{version: text("version")}, true
	}
	return alirePin{}, false
}

func stringOrList(value any) []string {
	switch typed := value.(type) {
	case string:
		if typed != "" {
			return []string{typed}
		}
	case []any:
		var list []string
		for _, item := range typed {
			if text, ok := item.(string); ok && text != "" {
				list = append(list, text)
			}
		}
		return list
	}
	return nil
}
