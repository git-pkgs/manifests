// Package puppet parses Puppetfile module declarations without evaluating Ruby.
package puppet

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

const defaultModuledir = "modules"

// moduleTitle is r10k's rule for a module title: name or owner/name, with - or / between.
var moduleTitle = regexp.MustCompile(`^(?:([A-Za-z0-9_]+)[-/])?([A-Za-z0-9_]+)$`)

var sha256Hex = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

func init() {
	core.Register("puppet", core.Manifest, &puppetfileParser{}, core.ExactMatch("Puppetfile"))
}

type puppetfileParser struct{}

func (p *puppetfileParser) Parse(_ string, content []byte) (*core.Result, error) {
	result := &core.Result{}
	locations := make(map[string]int)
	moduledir := defaultModuledir
	for _, statement := range rubyStatements(content) {
		call, ok := parseCall(statement)
		if !ok {
			continue
		}
		switch call.name {
		case "forge":
			if len(call.args) == 1 && len(call.opts) == 0 && call.args[0].kind == valueString && call.args[0].text != "" {
				result.Sources = append(result.Sources, core.Source{
					Kind:  core.SourceRegistry,
					Value: core.WithoutCredentials(call.args[0].text),
				})
			}
		case "moduledir":
			if len(call.args) == 1 && len(call.opts) == 0 && call.args[0].kind == valueString && call.args[0].text != "" {
				moduledir = call.args[0].text
			}
		case "mod":
			if dep, ok := moduleDependency(call, moduledir); ok {
				appendModule(result, locations, dep)
			}
		}
	}
	return result, nil
}

// moduleDependency reads one mod declaration, picking the module type in r10k's order (git,
// svn, local, forge, tarball) and then librarian-puppet's github_tarball and path.
func moduleDependency(call rubyCall, moduledir string) (core.Dependency, bool) {
	if len(call.args) == 0 || call.args[0].kind != valueString {
		return core.Dependency{}, false
	}
	match := moduleTitle.FindStringSubmatch(call.args[0].text)
	if match == nil {
		return core.Dependency{}, false
	}
	owner, shortName := match[1], match[2]
	dep := core.Dependency{Name: strings.Replace(call.args[0].text, "/", "-", 1), Scope: core.Runtime, Direct: true}

	version, ok := versionArgs(call.args[1:], len(call.opts) == 0)
	if !ok {
		return core.Dependency{}, false
	}
	if len(call.opts) == 0 {
		dep.Version = version
		return dep, owner != ""
	}

	opts := call.opts
	kind := opts.text("type")
	switch {
	case opts.has("git") || kind == "git":
		remote := opts.text("git")
		if remote == "" {
			remote = opts.text("source")
		}
		if remote == "" {
			return core.Dependency{}, false
		}
		dep.Source = gitSource(opts, core.WithoutCredentials(remote))
		dep.Version = version
	case opts.has("svn") || kind == "svn":
		// Subversion has no Source kind, so reporting the module would look like a Forge one.
		return core.Dependency{}, false
	case opts.truthy("local") || kind == "local":
		dep.Source = core.Source{Kind: core.SourcePath, Value: path.Join(moduledir, shortName)}
	case kind == "forge":
		if owner == "" || version != "" {
			return core.Dependency{}, false
		}
		value, _ := opts.get("version")
		dep.Version, ok = forgeVersion(value)
		if !ok {
			return core.Dependency{}, false
		}
	case kind == "tarball":
		source := opts.text("source")
		if source == "" {
			return core.Dependency{}, false
		}
		dep.Source = core.Source{Kind: core.SourceURL, Value: core.WithoutCredentials(source)}
		checksum := opts.text("version")
		if checksum == "" {
			checksum = opts.text("checksum")
		}
		if sha256Hex.MatchString(checksum) {
			dep.Integrity = "sha256-" + strings.ToLower(checksum)
		}
	case kind == "" && opts.text("github_tarball") != "":
		dep.Source = core.Source{Kind: core.SourceGitHub, Value: opts.text("github_tarball")}
		dep.Version = version
	case kind == "" && opts.text("path") != "":
		dep.Source = core.Source{Kind: core.SourcePath, Value: opts.text("path")}
		dep.Version = version
	default:
		return core.Dependency{}, false
	}
	return dep, true
}

// versionArgs joins librarian-puppet's positional constraints. Only a lone r10k :latest
// symbol is accepted besides strings, and it means no fixed version.
func versionArgs(args []rubyValue, alone bool) (string, bool) {
	if len(args) == 1 && alone && args[0].kind == valueSymbol && args[0].text == "latest" {
		return "", true
	}
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		if arg.kind != valueString || arg.text == "" {
			return "", false
		}
		parts = append(parts, arg.text)
	}
	return strings.Join(parts, ", "), true
}

func forgeVersion(value rubyValue) (string, bool) {
	switch {
	case value.kind == valueNone, value.kind == valueSymbol && value.text == "latest":
		return "", true
	case value.kind == valueString:
		return value.text, true
	}
	return "", false
}

// gitSource keeps the last of r10k's ref options, since each one replaces the others, and a
// librarian-puppet path as the subdirectory.
func gitSource(opts rubyOptions, remote string) core.Source {
	source := core.Source{Kind: core.SourceGit, Value: remote, Rel: opts.text("path")}
	last := ""
	for _, key := range opts.keys() {
		switch key {
		case "branch", "tag", "commit", "ref", "version":
			last = key
		}
	}
	value := opts.text(last)
	switch last {
	case "branch":
		source.Branch = value
	case "tag":
		source.Tag = value
	case "commit", "ref", "version":
		source.Ref = value
	}
	return source
}

func appendModule(result *core.Result, locations map[string]int, dep core.Dependency) {
	result.Dependencies = append(result.Dependencies, dep)
	result.Declarations = append(result.Declarations, core.Declaration{
		Name:     dep.Name,
		Version:  dep.Version,
		Scope:    dep.Scope,
		Direct:   true,
		Location: core.NextLocation(locations, "mod/"+url.PathEscape(dep.Name)),
		Source:   dep.Source,
	})
}
