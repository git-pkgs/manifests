package hackage

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("hackage", core.Manifest, &cabalProjectParser{}, core.ExactMatch("cabal.project"))
}

// cabalProjectParser parses the packages and constraints of cabal.project files.
type cabalProjectParser struct{}

var (
	cabalFieldRegex = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*:(.*)$`)
	// Constraint with an optional any., setup. or pkg:setup. qualifier.
	cabalProjectConstraintRegex = regexp.MustCompile(`^(any\.|setup\.|[A-Za-z0-9][A-Za-z0-9-]*:setup\.)?([A-Za-z0-9][A-Za-z0-9-]*)\s*(.*)$`)
	cabalPackageRegex           = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)\s*(.*)$`)
)

type cabalLine struct {
	indent int
	text   string
}

// cabalItem is a field or a section with its nested items.
type cabalItem struct {
	field    string
	value    string
	header   string
	children []cabalItem
}

func (p *cabalProjectParser) Parse(_ string, content []byte) (*core.Result, error) {
	var lines []cabalLine
	for line := range strings.SplitSeq(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		lines = append(lines, cabalLine{indent: indent, text: trimmed})
	}

	walker := &cabalProjectWalker{result: &core.Result{}, locations: make(map[string]int)}
	walker.walk(cabalItems(lines), "")
	return walker.result, nil
}

// cabalItems groups lines by indentation into fields and sections.
func cabalItems(lines []cabalLine) []cabalItem {
	var items []cabalItem
	for index := 0; index < len(lines); {
		line := lines[index]
		end := index + 1
		for end < len(lines) && lines[end].indent > line.indent {
			end++
		}
		if match := cabalFieldRegex.FindStringSubmatch(line.text); match != nil {
			parts := []string{strings.TrimSpace(match[2])}
			for _, continuation := range lines[index+1 : end] {
				parts = append(parts, continuation.text)
			}
			items = append(items, cabalItem{
				field: strings.ToLower(match[1]),
				value: strings.TrimSpace(strings.Join(parts, "\n")),
			})
		} else {
			items = append(items, cabalItem{header: line.text, children: cabalItems(lines[index+1 : end])})
		}
		index = end
	}
	return items
}

type cabalProjectWalker struct {
	result    *core.Result
	locations map[string]int
}

func (w *cabalProjectWalker) walk(items []cabalItem, marker string) {
	// Conditions of the current if/elif chain, negated by later branches.
	var chain []string
	for _, item := range items {
		if item.field != "" {
			chain = nil
			switch item.field {
			case "constraints":
				w.constraints(item.value, marker)
			case "extra-packages":
				w.extraPackages(item.value, marker)
			case "packages", "optional-packages":
				w.remotePackages(item.field, item.value, marker)
			}
			continue
		}

		keyword, rest, _ := strings.Cut(item.header, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToLower(keyword) {
		case "if":
			chain = []string{rest}
			w.walk(item.children, joinCabalConditions(marker, rest))
		case "elif":
			w.walk(item.children, joinCabalConditions(marker, negateCabalConditions(chain), rest))
			chain = append(chain, rest)
		case "else":
			w.walk(item.children, joinCabalConditions(marker, negateCabalConditions(chain)))
			chain = nil
		case "source-repository-package":
			chain = nil
			w.sourceRepository(item.children, marker)
		default:
			chain = nil
		}
	}
}

func (w *cabalProjectWalker) add(prefix string, dep core.Dependency, requirement string) {
	w.result.Dependencies = append(w.result.Dependencies, dep)
	w.result.Declarations = append(w.result.Declarations, core.Declaration{
		Name:        dep.Name,
		Version:     dep.Version,
		Scope:       dep.Scope,
		Direct:      dep.Direct,
		NoPURL:      dep.NoPURL,
		Location:    core.NextLocation(w.locations, prefix+"/"+url.PathEscape(dep.Name)),
		Source:      dep.Source,
		Marker:      dep.Marker,
		Requirement: requirement,
	})
}

// constraints reports versioned constraints, which are not direct dependencies.
func (w *cabalProjectWalker) constraints(value, marker string) {
	for _, entry := range splitCabalList(value, ",") {
		match := cabalProjectConstraintRegex.FindStringSubmatch(entry)
		if match == nil || !isCabalVersionRange(match[3]) {
			continue
		}
		scope := core.Runtime
		if match[1] != "" && match[1] != "any." {
			scope = core.Build
		}
		w.add("constraints", core.Dependency{
			Name:    match[2],
			Version: match[3],
			Scope:   scope,
			Marker:  marker,
		}, entry)
	}
}

func (w *cabalProjectWalker) extraPackages(value, marker string) {
	for _, entry := range splitCabalList(value, ",") {
		match := cabalPackageRegex.FindStringSubmatch(entry)
		if match == nil || (match[2] != "" && !isCabalVersionRange(match[2])) {
			continue
		}
		w.add("extra-packages", core.Dependency{
			Name:    match[1],
			Version: match[2],
			Scope:   core.Runtime,
			Direct:  true,
			Marker:  marker,
		}, entry)
	}
}

// remotePackages reports package archives listed by URL.
func (w *cabalProjectWalker) remotePackages(field, value, marker string) {
	for _, entry := range splitCabalList(value, ", \t\n") {
		if !strings.Contains(entry, "://") || strings.HasPrefix(entry, "file://") {
			continue
		}
		w.add(field, core.Dependency{
			Name:   entry,
			Scope:  core.Runtime,
			Direct: true,
			NoPURL: true,
			Source: core.Source{Kind: core.SourceURL, Value: entry},
			Marker: marker,
		}, entry)
	}
}

// sourceRepository reports a source-repository-package once per subdir.
func (w *cabalProjectWalker) sourceRepository(children []cabalItem, marker string) {
	fields := make(map[string]string)
	for _, child := range children {
		if child.field != "" {
			fields[child.field] = child.value
		}
	}
	location := fields["location"]
	if location == "" {
		return
	}
	kind := core.SourceURL
	if strings.EqualFold(fields["type"], "git") {
		kind = core.SourceGit
	}
	subdirs := strings.Fields(fields["subdir"])
	if len(subdirs) == 0 {
		subdirs = []string{""}
	}
	for _, subdir := range subdirs {
		name := location
		if subdir != "" {
			name = location + "/" + subdir
		}
		w.add("source-repository-package", core.Dependency{
			Name:   name,
			Scope:  core.Runtime,
			Direct: true,
			NoPURL: true,
			Source: core.Source{Kind: kind, Value: location, Branch: fields["branch"], Ref: fields["tag"], Rel: subdir},
			Marker: marker,
		}, location)
	}
}

func splitCabalList(value, separators string) []string {
	var entries []string
	for _, entry := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(separators, r) }) {
		if entry = strings.Join(strings.Fields(entry), " "); entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

func isCabalVersionRange(value string) bool {
	for _, operator := range []string{"==", ">=", "<=", "^>=", ">", "<", "("} {
		if strings.HasPrefix(value, operator) {
			return true
		}
	}
	return false
}

func joinCabalConditions(conditions ...string) string {
	var parts []string
	for _, condition := range conditions {
		if condition != "" {
			parts = append(parts, condition)
		}
	}
	if len(parts) == 1 {
		return parts[0]
	}
	for index, part := range parts {
		if strings.Contains(part, "&&") || strings.Contains(part, "||") {
			parts[index] = "(" + part + ")"
		}
	}
	return strings.Join(parts, " && ")
}

func negateCabalConditions(chain []string) string {
	var parts []string
	for _, condition := range chain {
		parts = append(parts, "!("+condition+")")
	}
	return strings.Join(parts, " && ")
}
