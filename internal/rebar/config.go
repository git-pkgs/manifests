package rebar

import (
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("hex", core.Manifest, &rebarConfigParser{}, core.ExactMatch("rebar.config"))
}

// rebarConfigParser parses the deps and plugins of rebar.config files.
type rebarConfigParser struct{}

type rebarConfigWalker struct {
	result    *core.Result
	locations map[string]int
}

func (p *rebarConfigParser) Parse(filename string, content []byte) (*core.Result, error) {
	terms, err := parseErlangTerms(string(content))
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	walker := &rebarConfigWalker{result: &core.Result{}, locations: make(map[string]int)}
	walker.options(terms, "", core.Runtime)
	return walker.result, nil
}

// options reads deps, plugins and profiles from a list of config entries.
func (w *rebarConfigWalker) options(entries []erlTerm, prefix string, scope core.Scope) {
	for _, entry := range entries {
		if entry.kind != termTuple || len(entry.items) != 2 || entry.items[0].kind != termAtom {
			continue
		}
		key, value := entry.items[0].value, entry.items[1]
		switch key {
		case "deps":
			w.deps(value, prefix+"deps", scope)
		case "plugins", "project_plugins":
			w.deps(value, prefix+key, core.Build)
		case "profiles":
			if prefix != "" || value.kind != termList {
				continue
			}
			for _, profile := range value.items {
				if profile.kind != termTuple || len(profile.items) != 2 || profile.items[0].kind != termAtom || profile.items[1].kind != termList {
					continue
				}
				name := profile.items[0].value
				w.options(profile.items[1].items, "profiles/"+name+"/", profileScope(name))
			}
		}
	}
}

func profileScope(profile string) core.Scope {
	switch profile {
	case "test":
		return core.Test
	case "prod":
		return core.Runtime
	}
	return core.Development
}

func (w *rebarConfigWalker) deps(list erlTerm, prefix string, scope core.Scope) {
	if list.kind != termList {
		return
	}
	for _, entry := range list.items {
		app, dep, ok := rebarDependency(entry)
		if !ok {
			continue
		}
		dep.Scope = scope
		dep.Direct = true
		w.result.Dependencies = append(w.result.Dependencies, dep)
		w.result.Declarations = append(w.result.Declarations, core.Declaration{
			Name:     dep.Name,
			Version:  dep.Version,
			Scope:    dep.Scope,
			Direct:   true,
			Location: core.NextLocation(w.locations, prefix+"/"+app),
			Source:   dep.Source,
		})
	}
}

// rebarDependency reads a deps entry and returns its application name.
func rebarDependency(entry erlTerm) (string, core.Dependency, bool) {
	if entry.kind == termAtom {
		return entry.value, core.Dependency{Name: entry.value}, true
	}
	if entry.kind != termTuple || len(entry.items) < 2 || entry.items[0].kind != termAtom {
		return "", core.Dependency{}, false
	}
	app := entry.items[0].value
	dep := core.Dependency{Name: app}
	rest := entry.items[1:]
	if rest[0].kind == termString {
		dep.Version = rest[0].value
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return app, dep, true
	}
	if pkg, ok := rest[0].tagged("pkg"); ok {
		// {pkg, Name} installs the Hex package Name under the app name.
		if len(pkg) == 0 || pkg[0].kind != termAtom {
			return "", core.Dependency{}, false
		}
		dep.Name = pkg[0].value
		return app, dep, true
	}
	source, ok := rebarSource(rest[0])
	if !ok {
		return "", core.Dependency{}, false
	}
	// A version next to a source is a rebar2 regex such as ".*", not a version.
	dep.Version = ""
	dep.Source = source
	return app, dep, true
}

// rebarSource reads {git, URL, Spec}, {git_subdir, URL, Spec, Dir} or {hg, URL, Spec}.
func rebarSource(term erlTerm) (core.Source, bool) {
	if term.kind != termTuple || len(term.items) < 2 || term.items[0].kind != termAtom || term.items[1].kind != termString {
		return core.Source{}, false
	}
	kind := term.items[0].value
	source := core.Source{Kind: core.SourceURL, Value: term.items[1].value}
	if kind == "git" || kind == "git_subdir" {
		source.Kind = core.SourceGit
	}
	if len(term.items) > 2 {
		spec := term.items[2]
		switch {
		case spec.kind == termString:
			source.Ref = spec.value
		case spec.kind == termTuple && len(spec.items) == 2 && spec.items[1].kind == termString:
			switch {
			case spec.items[0].isAtom("branch"):
				source.Branch = spec.items[1].value
			case spec.items[0].isAtom("tag"):
				source.Tag = spec.items[1].value
			case spec.items[0].isAtom("ref"):
				source.Ref = spec.items[1].value
			}
		}
	}
	if kind == "git_subdir" && len(term.items) > 3 && term.items[3].kind == termString {
		source.Rel = term.items[3].value
	}
	return source, true
}
