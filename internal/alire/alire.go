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
		source := pins[declared.name]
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
			Name:     name,
			Source:   pins[name],
			Location: "pins/" + url.PathEscape(name),
		})
	}
	return result, nil
}

type alireDependency struct {
	name       string
	constraint string
	marker     string
}

// readDependencies reads a depends-on value: a table, or an array of tables,
// of crate = "range" entries. A key written case(variable) selects entries by
// the variable's value, and each selected set is reported with a marker such
// as os=linux. Entries are returned in sorted key order, except that array
// elements keep their order.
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

// readCases reads the table behind a case(variable) key, whose keys are the
// values of the variable.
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

// caseVariable returns the variable of a case(variable) key.
func caseVariable(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, "case(")
	if !ok || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	variable := strings.TrimSpace(strings.TrimSuffix(rest, ")"))
	return variable, variable != ""
}

// readPins reads pins: a table, or an array of tables, of crate = { path = ...
// } or { url = ..., commit = ... } overrides.
func readPins(value any) map[string]core.Source {
	pins := make(map[string]core.Source)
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
			if source, ok := pinSource(fields); ok {
				pins[name] = source
			}
		}
	}
	return pins
}

func pinSource(fields map[string]any) (core.Source, bool) {
	text := func(key string) string {
		value, _ := fields[key].(string)
		return value
	}
	if path := text("path"); path != "" {
		return core.Source{Kind: core.SourcePath, Value: path}, true
	}
	if remote := text("url"); remote != "" {
		return core.Source{
			Kind:   core.SourceGit,
			Value:  remote,
			Branch: text("branch"),
			Ref:    text("commit"),
			Rel:    text("subdir"),
		}, true
	}
	return core.Source{}, false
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
