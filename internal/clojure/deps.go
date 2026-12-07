package clojure

import (
	"errors"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("clojars", core.Manifest, &depsEDNParser{}, core.ExactMatch("deps.edn", "bb.edn"))
}

// depsEDNParser parses the deps and alias deps of deps.edn and bb.edn files.
type depsEDNParser struct{}

// aliasDepKeys are the alias keys that add or replace dependencies.
var aliasDepKeys = []string{"extra-deps", "replace-deps", "deps"}

// gitHosts infers a repository URL from a lib such as io.github.user/repo.
var gitHosts = map[string]struct{ base, suffix string }{
	"io.github":     {"https://github.com/", ".git"},
	"com.github":    {"https://github.com/", ".git"},
	"io.gitlab":     {"https://gitlab.com/", ".git"},
	"com.gitlab":    {"https://gitlab.com/", ".git"},
	"io.bitbucket":  {"https://bitbucket.org/", ".git"},
	"org.bitbucket": {"https://bitbucket.org/", ".git"},
	"org.codeberg":  {"https://codeberg.org/", ".git"},
	"page.codeberg": {"https://codeberg.org/", ".git"},
	"ht.sr":         {"https://git.sr.ht/~", ""},
}

type depsWalker struct {
	result    *core.Result
	locations map[string]int
}

func (p *depsEDNParser) Parse(filename string, content []byte) (*core.Result, error) {
	root, err := parseEDN(string(content))
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	if root.kind != ednMap {
		return nil, &core.ParseError{Filename: filename, Err: errors.New("top-level value is not a map")}
	}

	walker := &depsWalker{result: &core.Result{}, locations: make(map[string]int)}
	if deps, ok := root.get("deps"); ok {
		walker.deps(deps, "deps", core.Runtime)
	}
	if aliases, ok := root.get("aliases"); ok && aliases.kind == ednMap {
		for index := 0; index+1 < len(aliases.items); index += 2 {
			name, alias := aliases.items[index], aliases.items[index+1]
			if name.kind != ednKeyword {
				continue
			}
			for _, key := range aliasDepKeys {
				if deps, ok := alias.get(key); ok {
					walker.deps(deps, "aliases/"+name.text+"/"+key, aliasScope(name.text))
				}
			}
		}
	}
	return walker.result, nil
}

// aliasScope maps an alias name such as test or build to a scope.
func aliasScope(alias string) core.Scope {
	name := strings.ToLower(alias)
	switch {
	case strings.Contains(name, "test"):
		return core.Test
	case name == "build" || strings.HasPrefix(name, "build/"):
		return core.Build
	}
	return core.Development
}

func (w *depsWalker) deps(deps ednValue, prefix string, scope core.Scope) {
	if deps.kind != ednMap {
		return
	}
	for index := 0; index+1 < len(deps.items); index += 2 {
		lib, coord := deps.items[index], deps.items[index+1]
		if lib.kind != ednSymbol {
			continue
		}
		dep, ok := depsCoordinate(lib.text, coord)
		if !ok {
			continue
		}
		dep.Scope = scope
		dep.Direct = true
		w.result.Dependencies = append(w.result.Dependencies, dep)
		w.result.Declarations = append(w.result.Declarations, core.Declaration{
			Name:     dep.Name,
			Version:  dep.Version,
			Scope:    scope,
			Direct:   true,
			Location: core.NextLocation(w.locations, prefix+"/"+lib.text),
			Source:   dep.Source,
		})
	}
}

// depsCoordinate reads a Maven, git or local coordinate for lib.
func depsCoordinate(lib string, coord ednValue) (core.Dependency, bool) {
	if coord.kind != ednMap {
		return core.Dependency{}, false
	}
	// A $classifier suffix selects an artifact of the same library.
	name, _, _ := strings.Cut(lib, "$")
	dep := core.Dependency{Name: name}

	if version := coord.str("mvn/version"); version != "" {
		dep.Version = version
		return dep, true
	}
	if root := coord.str("local/root"); root != "" {
		dep.Source = core.Source{Kind: core.SourcePath, Value: root}
		return dep, true
	}

	url := coord.str("git/url")
	sha := firstNonEmpty(coord.str("git/sha"), coord.str("sha"))
	tag := firstNonEmpty(coord.str("git/tag"), coord.str("tag"))
	if url == "" && sha == "" && tag == "" {
		return core.Dependency{}, false
	}
	if url == "" {
		url = inferGitURL(name)
	}
	dep.Source = core.Source{Kind: core.SourceGit, Value: url, Tag: tag, Ref: sha, Rel: coord.str("deps/root")}
	return dep, true
}

// inferGitURL builds the repository URL tools.deps infers for a lib.
func inferGitURL(lib string) string {
	group, repo, ok := strings.Cut(lib, "/")
	if !ok {
		return ""
	}
	for prefix, host := range gitHosts {
		if user, ok := strings.CutPrefix(group, prefix+"."); ok && user != "" {
			return host.base + user + "/" + repo + host.suffix
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
