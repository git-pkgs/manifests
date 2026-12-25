package vcpkg

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("vcpkg", core.Manifest, &controlParser{}, core.CustomMatch(controlMatch))
}

// controlMatch matches ports/<port>/CONTROL, the classic vcpkg port file.
func controlMatch(filename string) bool {
	name := filepath.ToSlash(filename)
	if path.Base(name) != "CONTROL" {
		return false
	}
	return path.Base(path.Dir(path.Dir(name))) == "ports"
}

// controlParser parses classic vcpkg CONTROL files. The first paragraph
// describes the port and each later paragraph declares one feature.
type controlParser struct{}

type controlParagraph map[string]string

func (p *controlParser) Parse(_ string, content []byte) (*core.Result, error) {
	paragraphs := controlParagraphs(string(content))
	result := &core.Result{}
	if len(paragraphs) == 0 {
		return result, nil
	}
	result.Name = paragraphs[0]["Source"]
	result.Version = paragraphs[0]["Version"]

	locations := make(map[string]int)
	for index, paragraph := range paragraphs {
		scope := core.Runtime
		prefix := "Build-Depends"
		if index > 0 {
			feature := paragraph["Feature"]
			if feature == "" {
				continue
			}
			scope = core.Optional
			prefix = "Feature/" + feature + "/Build-Depends"
		}
		for _, entry := range splitControlList(paragraph["Build-Depends"]) {
			dependency, ok := parseControlDependency(entry)
			// A port enabling one of its own features is not a dependency.
			if !ok || dependency.name == result.Name {
				continue
			}
			result.Dependencies = append(result.Dependencies, core.Dependency{
				Name:   dependency.name,
				Scope:  scope,
				Direct: true,
				Extras: dependency.features,
				Marker: dependency.platform,
			})
			result.Declarations = append(result.Declarations, core.Declaration{
				Name:        dependency.name,
				Scope:       scope,
				Direct:      true,
				Location:    core.NextLocation(locations, prefix+"/"+dependency.name),
				Extras:      dependency.features,
				Marker:      dependency.platform,
				Requirement: entry,
			})
		}
	}
	return result, nil
}

// controlParagraphs splits a CONTROL file into blank-line separated
// paragraphs of fields. Lines starting with white space continue the
// previous field and lines starting with "#" are comments.
func controlParagraphs(content string) []controlParagraph {
	var paragraphs []controlParagraph
	var current controlParagraph
	var field string
	for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		switch {
		case strings.TrimSpace(line) == "":
			if current != nil {
				paragraphs = append(paragraphs, current)
			}
			current, field = nil, ""
		case strings.HasPrefix(line, "#"):
		case line[0] == ' ' || line[0] == '\t':
			if current != nil && field != "" {
				current[field] += "\n" + strings.TrimSpace(line)
			}
		default:
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				field = ""
				continue
			}
			if current == nil {
				current = controlParagraph{}
			}
			field = strings.TrimSpace(key)
			current[field] = strings.TrimSpace(value)
		}
	}
	if current != nil {
		paragraphs = append(paragraphs, current)
	}
	return paragraphs
}

// splitControlList splits a comma separated field, ignoring commas inside
// the feature brackets or platform parentheses of an entry.
func splitControlList(value string) []string {
	var entries []string
	depth := 0
	start := 0
	add := func(end int) {
		if entry := strings.Join(strings.Fields(value[start:end]), " "); entry != "" {
			entries = append(entries, entry)
		}
	}
	for index, c := range value {
		switch c {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case ',':
			if depth == 0 {
				add(index)
				start = index + 1
			}
		}
	}
	add(len(value))
	return entries
}

type controlDependency struct {
	name     string
	features []string
	platform string
}

// parseControlDependency reads an entry such as "curl[core,ssl] (windows)".
func parseControlDependency(entry string) (controlDependency, bool) {
	var dependency controlDependency
	rest := entry
	if open := strings.IndexByte(rest, '('); open >= 0 {
		closing := strings.LastIndexByte(rest, ')')
		if closing < open {
			return dependency, false
		}
		dependency.platform = strings.TrimSpace(rest[open+1 : closing])
		rest = rest[:open]
	}
	if open := strings.IndexByte(rest, '['); open >= 0 {
		closing := strings.IndexByte(rest, ']')
		if closing < open {
			return dependency, false
		}
		for feature := range strings.SplitSeq(rest[open+1:closing], ",") {
			if feature = strings.TrimSpace(feature); feature != "" {
				dependency.features = append(dependency.features, feature)
			}
		}
		rest = rest[:open]
	}
	dependency.name = strings.TrimSpace(rest)
	if dependency.name == "" || strings.ContainsAny(dependency.name, " \t") {
		return dependency, false
	}
	return dependency, true
}
