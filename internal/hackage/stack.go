package hackage

import (
	"fmt"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("hackage", core.Manifest, &stackYAMLParser{}, core.ExactMatch("stack.yaml"))
}

// stackYAMLParser parses the extra-deps of a Stack project file.
type stackYAMLParser struct{}

func (p *stackYAMLParser) Parse(filename string, content []byte) (*core.Result, error) {
	var project struct {
		ExtraDeps []any `yaml:"extra-deps"`
	}
	if err := yaml.Unmarshal(content, &project); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	result := &core.Result{}
	locations := make(map[string]int)
	for _, entry := range project.ExtraDeps {
		requirement, _ := entry.(string)
		for _, dep := range stackExtraDeps(entry) {
			result.Dependencies = append(result.Dependencies, dep)
			result.Declarations = append(result.Declarations, core.Declaration{
				Name:        dep.Name,
				Version:     dep.Version,
				Scope:       dep.Scope,
				Direct:      true,
				NoPURL:      dep.NoPURL,
				Location:    core.NextLocation(locations, "extra-deps/"+url.PathEscape(dep.Name)),
				Source:      dep.Source,
				Requirement: strings.TrimSpace(requirement),
			})
		}
	}
	return result, nil
}

// stackExtraDeps returns the dependencies of one extra-deps entry.
func stackExtraDeps(entry any) []core.Dependency {
	switch value := entry.(type) {
	case string:
		if dep, ok := stackStringDep(strings.TrimSpace(value)); ok {
			return []core.Dependency{dep}
		}
	case map[string]any:
		return stackMapDeps(value)
	}
	return nil
}

func stackStringDep(value string) (core.Dependency, bool) {
	switch {
	case value == "":
		return core.Dependency{}, false
	case isStackPath(value):
		return stackSourceDep(value, core.Source{Kind: core.SourcePath, Value: stackPath(value)}), true
	case strings.Contains(value, "://"):
		return stackSourceDep(value, core.Source{Kind: core.SourceURL, Value: value}), true
	}
	if dep, ok := stackHackageDep(value); ok {
		return dep, true
	}
	// Stack reads any other string, such as my-package or dir/pkg, as a local path.
	return stackSourceDep(value, core.Source{Kind: core.SourcePath, Value: value}), true
}

// stackHackageDep reads a package identifier such as text-2.0.2@sha256:...
func stackHackageDep(value string) (core.Dependency, bool) {
	name, version, integrity := parseHackageRef(value)
	if name == "" || version == "" || strings.ContainsAny(name, "/\\") {
		return core.Dependency{}, false
	}
	return core.Dependency{
		Name:      name,
		Version:   version,
		Scope:     core.Runtime,
		Integrity: integrity,
		Direct:    true,
	}, true
}

func stackMapDeps(value map[string]any) []core.Dependency {
	text := func(key string) string {
		if field, ok := value[key]; ok && field != nil {
			return strings.TrimSpace(fmt.Sprint(field))
		}
		return ""
	}

	if hackage := text("hackage"); hackage != "" {
		if dep, ok := stackHackageDep(hackage); ok {
			return []core.Dependency{dep}
		}
		return nil
	}

	var name string
	var source core.Source
	integrity := ""
	switch {
	case text("git") != "":
		name = text("git")
		source = core.Source{Kind: core.SourceGit, Value: name, Ref: text("commit")}
	case text("github") != "":
		name = text("github")
		source = core.Source{Kind: core.SourceGitHub, Value: name, Ref: text("commit")}
	case text("hg") != "":
		name = text("hg")
		source = core.Source{Kind: core.SourceURL, Value: name, Ref: text("commit")}
	case text("archive") != "" || text("url") != "":
		name = text("archive")
		if name == "" {
			name = text("url")
		}
		source = core.Source{Kind: core.SourceURL, Value: name}
		if isStackPath(name) {
			source = core.Source{Kind: core.SourcePath, Value: stackPath(name)}
		}
		if sha := text("sha256"); sha != "" {
			integrity = "sha256-" + sha
		}
	default:
		return nil
	}

	subdirs := stackSubdirs(value)
	if len(subdirs) == 0 {
		subdirs = []string{""}
	}
	deps := make([]core.Dependency, 0, len(subdirs))
	for _, subdir := range subdirs {
		dep := stackSourceDep(name, source)
		dep.Source.Rel = subdir
		if subdir != "" {
			dep.Name = name + "/" + subdir
		}
		dep.Integrity = integrity
		deps = append(deps, dep)
	}
	return deps
}

// stackSourceDep is a source-only entry named by its location.
func stackSourceDep(name string, source core.Source) core.Dependency {
	return core.Dependency{
		Name:   name,
		Scope:  core.Runtime,
		Direct: true,
		NoPURL: true,
		Source: source,
	}
}

func stackSubdirs(value map[string]any) []string {
	var subdirs []string
	if list, ok := value["subdirs"].([]any); ok {
		for _, item := range list {
			if subdir := strings.TrimSpace(fmt.Sprint(item)); subdir != "" {
				subdirs = append(subdirs, subdir)
			}
		}
	}
	if subdir, ok := value["subdir"].(string); ok && strings.TrimSpace(subdir) != "" {
		subdirs = append(subdirs, strings.TrimSpace(subdir))
	}
	return subdirs
}

func isStackPath(value string) bool {
	return value == "." || value == ".." || strings.HasPrefix(value, "./") ||
		strings.HasPrefix(value, "../") || strings.HasPrefix(value, "/") ||
		strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "file://")
}

// stackPath returns a local location as a path, without any file:// scheme.
func stackPath(value string) string {
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme == "file" {
		return parsed.Path
	}
	return value
}
