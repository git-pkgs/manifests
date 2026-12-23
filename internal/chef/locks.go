package chef

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/url"
	"sort"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("chef", core.Manifest, &policyfileParser{}, core.ExactMatch("Policyfile.rb"))
	core.Register("chef", core.Lockfile, &berksfileLockParser{}, core.ExactMatch("Berksfile.lock"))
	core.Register("chef", core.Lockfile, &policyfileLockParser{}, core.ExactMatch("Policyfile.lock.json"))
}

const defaultSupermarket = "https://supermarket.chef.io"

// policyfileParser reads the literal declarations of a Policyfile.rb without
// evaluating Ruby. A statement that is not a literal call is skipped and does
// not hide the declarations around it.
type policyfileParser struct{}

func (p *policyfileParser) Parse(_ string, content []byte) (*core.Result, error) {
	result := &core.Result{}
	locations := make(map[string]int)
	for _, statement := range rubyStatements(content) {
		if source, ok := policyfileDefaultSource(statement); ok {
			result.Sources = append(result.Sources, source)
			continue
		}
		call, ok := parseRubyCall(statement)
		if !ok {
			continue
		}
		switch call.name {
		case "name":
			if call.hasExactPositionalCount(1) && call.positional[0] != "" {
				result.Name = call.positional[0]
			}
		case "cookbook":
			if len(call.positional) == 0 || len(call.positional) > 2 || call.positional[0] == "" {
				continue
			}
			source, ok := cookbookSource(call.keywords)
			if !ok {
				continue
			}
			appendChefDependency(result, locations, "cookbooks", call.positional, source)
		}
	}
	return result, nil
}

// policyfileDefaultSource reads default_source :symbol [, 'url']. The symbol
// is not a string literal, so parseRubyCall cannot read the statement.
func policyfileDefaultSource(statement string) (core.Source, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(statement), "default_source")
	if !ok || rest == "" || isRubyIdentifierByte(rest[0]) {
		return core.Source{}, false
	}
	rest = strings.TrimSpace(rest)
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "("))
	rest = strings.TrimSpace(strings.TrimSuffix(rest, ")"))
	if !strings.HasPrefix(rest, ":") {
		return core.Source{}, false
	}
	kind, after, _ := strings.Cut(rest[1:], ",")
	kind = strings.TrimSpace(kind)
	for i := 0; i < len(kind); i++ {
		if !isRubyIdentifierByte(kind[i]) {
			return core.Source{}, false
		}
	}
	after = strings.TrimSpace(after)
	if after == "" {
		if kind == "supermarket" || kind == "community" {
			return core.Source{Kind: core.SourceRegistry, Value: defaultSupermarket}, true
		}
		return core.Source{}, false
	}
	call, ok := parseRubyCall("default_source " + after)
	if !ok || !call.hasExactPositionalCount(1) || call.positional[0] == "" {
		return core.Source{}, false
	}
	return core.Source{Kind: core.SourceRegistry, Value: call.positional[0]}, true
}

// berksfileLockParser reads a Berkshelf 3 Berksfile.lock: the DEPENDENCIES
// section lists what the Berksfile asked for and the GRAPH section lists the
// versions chosen, with the cookbooks each one needs.
type berksfileLockParser struct{}

type berksEntry struct {
	name       string
	constraint string
	options    map[string]string
}

func (p *berksfileLockParser) Parse(_ string, content []byte) (*core.Result, error) {
	var requested, graph []berksEntry
	var section string
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		text := strings.TrimSpace(line)
		switch {
		case indent == 0:
			section = text
		case indent == 2 && (section == "DEPENDENCIES" || section == "GRAPH"):
			name, parenthesized := splitBerksEntry(text)
			if name == "" {
				continue
			}
			entry := berksEntry{name: name, constraint: parenthesized}
			if section == "DEPENDENCIES" {
				requested = append(requested, entry)
			} else {
				graph = append(graph, entry)
			}
		case indent >= 4 && section == "DEPENDENCIES" && len(requested) > 0:
			key, value, ok := strings.Cut(text, ":")
			if !ok {
				continue
			}
			last := &requested[len(requested)-1]
			if last.options == nil {
				last.options = make(map[string]string)
			}
			last.options[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, &core.ParseError{Filename: "Berksfile.lock", Err: err}
	}

	direct := make(map[string]berksEntry, len(requested))
	for _, entry := range requested {
		direct[entry.name] = entry
	}
	result := &core.Result{}
	seen := make(map[string]bool, len(graph))
	for _, node := range graph {
		if seen[node.name] {
			continue
		}
		seen[node.name] = true
		result.Dependencies = append(result.Dependencies, berksDependency(node.name, node.constraint, direct))
	}
	for _, entry := range requested {
		if !seen[entry.name] {
			seen[entry.name] = true
			result.Dependencies = append(result.Dependencies, berksDependency(entry.name, "", direct))
		}
	}
	return result, nil
}

func berksDependency(name, version string, direct map[string]berksEntry) core.Dependency {
	dependency := core.Dependency{
		Name:        name,
		Version:     version,
		Scope:       core.Runtime,
		DirectKnown: true,
	}
	requested, ok := direct[name]
	if !ok {
		return dependency
	}
	dependency.Direct = true
	dependency.Source = berksSource(requested.options)
	dependency.Requests = []core.DependencyRequest{{
		Name:       name,
		Constraint: requested.constraint,
		Scope:      core.Runtime,
		Location:   "dependencies/" + url.PathEscape(name),
	}}
	return dependency
}

// splitBerksEntry splits "name (value)" into name and value. The value is empty
// when the entry has no parentheses.
func splitBerksEntry(text string) (string, string) {
	open := strings.Index(text, " (")
	if open < 0 || !strings.HasSuffix(text, ")") {
		return strings.TrimSpace(text), ""
	}
	return strings.TrimSpace(text[:open]), strings.TrimSpace(text[open+2 : len(text)-1])
}

func berksSource(options map[string]string) core.Source {
	var source core.Source
	switch {
	case options["git"] != "":
		source = core.Source{Kind: core.SourceGit, Value: options["git"]}
	case options["github"] != "":
		source = core.Source{Kind: core.SourceGitHub, Value: options["github"]}
	case options["path"] != "":
		source = core.Source{Kind: core.SourcePath, Value: options["path"]}
	default:
		return core.Source{}
	}
	source.Branch = options["branch"]
	source.Tag = options["tag"]
	source.Ref = options["revision"]
	if source.Ref == "" {
		source.Ref = options["ref"]
	}
	source.Rel = options["rel"]
	return source
}

// policyfileLockParser reads Policyfile.lock.json. cookbook_locks holds the
// chosen version and source of every cookbook, and solution_dependencies names
// the cookbooks the Policyfile asked for.
type policyfileLockParser struct{}

type policyfileLockDocument struct {
	CookbookLocks        map[string]json.RawMessage `json:"cookbook_locks"`
	SolutionDependencies struct {
		Policyfile json.RawMessage `json:"Policyfile"`
	} `json:"solution_dependencies"`
}

type policyfileCookbookLock struct {
	Version       string `json:"version"`
	SourceOptions struct {
		ArtifactServer string `json:"artifactserver"`
		Path           string `json:"path"`
		Git            string `json:"git"`
		GitHub         string `json:"github"`
		Revision       string `json:"revision"`
		Branch         string `json:"branch"`
		Tag            string `json:"tag"`
		Ref            string `json:"ref"`
		Rel            string `json:"rel"`
	} `json:"source_options"`
}

func (p *policyfileLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var document policyfileLockDocument
	if err := json.Unmarshal(content, &document); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var requested [][]string
	directKnown := len(document.SolutionDependencies.Policyfile) > 0 &&
		json.Unmarshal(document.SolutionDependencies.Policyfile, &requested) == nil
	constraints := make(map[string]string, len(requested))
	for _, pair := range requested {
		if len(pair) >= 1 && pair[0] != "" {
			constraint := ""
			if len(pair) >= 2 {
				constraint = pair[1]
			}
			constraints[pair[0]] = constraint
		}
	}

	names := make([]string, 0, len(document.CookbookLocks))
	for name := range document.CookbookLocks {
		if name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	result := &core.Result{}
	for _, name := range names {
		var lock policyfileCookbookLock
		if json.Unmarshal(document.CookbookLocks[name], &lock) != nil {
			continue
		}
		options := lock.SourceOptions
		dependency := core.Dependency{
			Name:        name,
			Version:     lock.Version,
			Scope:       core.Runtime,
			DirectKnown: directKnown,
			RegistryURL: options.ArtifactServer,
		}
		switch {
		case options.Git != "":
			dependency.Source = core.Source{Kind: core.SourceGit, Value: options.Git}
		case options.GitHub != "":
			dependency.Source = core.Source{Kind: core.SourceGitHub, Value: options.GitHub}
		case options.Path != "":
			dependency.Source = core.Source{Kind: core.SourcePath, Value: options.Path}
		}
		if dependency.Source.Kind != "" {
			dependency.Source.Branch = options.Branch
			dependency.Source.Tag = options.Tag
			dependency.Source.Ref = options.Revision
			if dependency.Source.Ref == "" {
				dependency.Source.Ref = options.Ref
			}
			dependency.Source.Rel = options.Rel
		}
		if constraint, ok := constraints[name]; ok {
			dependency.Direct = true
			dependency.Requests = []core.DependencyRequest{{
				Name:       name,
				Constraint: constraint,
				Scope:      core.Runtime,
				Location:   "solution_dependencies/Policyfile/" + url.PathEscape(name),
			}}
		}
		result.Dependencies = append(result.Dependencies, dependency)
	}
	return result, nil
}
