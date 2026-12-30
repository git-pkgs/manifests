// Package jsonnet parses Jsonnet Bundler manifests and lockfiles.
package jsonnet

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/git-pkgs/purl"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("jsonnet", core.Manifest, parser{core.Manifest}, core.ExactMatch("jsonnetfile.json"))
	core.Register("jsonnet", core.Lockfile, parser{core.Lockfile}, core.ExactMatch("jsonnetfile.lock.json"))
}

type parser struct{ kind core.Kind }

type dependency struct {
	Source struct {
		Git   *struct{ Remote, Subdir string }
		Local *struct{ Directory string }
	}
	Version string
	Sum     string
}

func (p parser) Parse(filename string, content []byte) (*core.Result, error) {
	var doc struct {
		Version      uint
		Dependencies []json.RawMessage
	}
	if err := json.Unmarshal(content, &doc); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	// Versionless (v0) files use the same source fields as v1.
	if doc.Version > 1 {
		return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("unsupported jsonnetfile version %d", doc.Version)}
	}

	result := &core.Result{}
	for i, raw := range doc.Dependencies {
		var entry dependency
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}
		dep := p.parseDependency(entry)
		if dep.Name == "" {
			continue
		}
		dep.Scope = core.Runtime
		if p.kind == core.Manifest {
			dep.Direct, dep.DirectKnown = true, true
			result.Declarations = append(result.Declarations, core.Declaration{
				Name: dep.Name, Version: dep.Version, Source: dep.Source, Scope: dep.Scope,
				Direct: true, Ecosystem: dep.Ecosystem, PURL: dep.PURL, NoPURL: dep.NoPURL,
				Location: fmt.Sprintf("dependencies/%d", i),
			})
		}
		result.Dependencies = append(result.Dependencies, dep)
	}
	return result, nil
}

var commitID = regexp.MustCompile(`^([[:xdigit:]]{40}|[[:xdigit:]]{64})$`)

// Jsonnet Bundler also accepts host/owner/repo with an implicit HTTPS scheme.
var shorthandRemote = regexp.MustCompile(`^[[:alnum:]][[:alnum:].-]{1,61}[[:alnum:]]\.[[:alpha:]]{2,}/[[:alnum:]_.~-]+(/[[:alnum:]_.-]+)+$`)

func gitCoordinate(remote string) string {
	if scheme, _, ok := strings.Cut(remote, ":"); ok && strings.EqualFold(scheme, "file") {
		return ""
	}
	if shorthandRemote.MatchString(remote) {
		remote = "https://" + remote
	}
	return core.GitCoordinate(remote)
}

func (p parser) parseDependency(entry dependency) core.Dependency {
	git, local := entry.Source.Git, entry.Source.Local
	if local != nil && git == nil && p.kind == core.Manifest {
		return core.Dependency{
			Name: local.Directory, Version: entry.Version, NoPURL: true,
			Source: core.Source{Kind: core.SourcePath, Value: local.Directory},
		}
	}
	if git == nil || local != nil {
		return core.Dependency{}
	}

	// A legacy import alias can differ from the package's repository and subdirectory.
	remote := core.WithoutCredentials(git.Remote)
	repo := gitCoordinate(remote)
	subdir := strings.TrimSuffix(strings.TrimPrefix(git.Subdir, "/"), "/")
	if !fs.ValidPath(repo) || strings.ContainsRune(repo, '\\') || strings.ContainsRune(subdir, '\\') ||
		(subdir != "" && (subdir == "." || !fs.ValidPath(subdir))) {
		return core.Dependency{}
	}
	dep := core.Dependency{
		Name: repo, Version: entry.Version, Ecosystem: "git",
		Source: core.Source{Kind: core.SourceGit, Value: remote, Ref: entry.Version, Rel: git.Subdir},
	}
	if subdir != "" {
		dep.Name += "/" + subdir
	}
	var pin string
	if p.kind == core.Lockfile {
		if !commitID.MatchString(entry.Version) {
			return core.Dependency{}
		}
		pin = entry.Version
		dep.Integrity = entry.Sum
	}
	i := strings.LastIndexByte(repo, '/')
	id := purl.New("git", repo[:i], repo[i+1:], pin, nil)
	id.Subpath = subdir
	dep.PURL = id.String()
	return dep
}
