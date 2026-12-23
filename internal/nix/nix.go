package nix

import (
	"encoding/json"
	"github.com/git-pkgs/manifests/internal/core"
	"strings"
)

func init() {
	core.Register("nix", core.Manifest, &flakeNixParser{}, core.ExactMatch("flake.nix"))
	core.Register("nix", core.Lockfile, &flakeLockParser{}, core.ExactMatch("flake.lock"))
	core.Register("nix", core.Lockfile, &sourcesJSONParser{}, core.ExactMatch("sources.json"))
}

// flakeNixParser parses flake.nix files. It reads only the inputs attribute of
// the root attribute set, without evaluating Nix, so declarations elsewhere
// in the file, such as in outputs, are not mistaken for inputs.
type flakeNixParser struct{}

func (p *flakeNixParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	seen := make(map[string]bool)
	for _, input := range flakeInputs(parseNixBindings(content)) {
		version, ok := flakeInputVersion(input.fields)
		if !ok || seen[input.name] {
			continue
		}
		seen[input.name] = true
		deps = append(deps, core.Dependency{
			Name:    input.name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}
	return &core.Result{Dependencies: deps}, nil
}

type flakeInput struct {
	name   string
	fields map[string]string
}

// flakeInputs groups the literal inputs.NAME.FIELD bindings by input name, in
// order of first appearance. Nested overrides (inputs.NAME.inputs...) and
// follows entries are not fields of the input itself and are left out.
func flakeInputs(bindings []nixBinding) []flakeInput {
	var inputs []flakeInput
	index := make(map[string]int)
	for _, binding := range bindings {
		if len(binding.path) != 3 || binding.path[0] != "inputs" {
			continue
		}
		name, field := binding.path[1], binding.path[2]
		i, ok := index[name]
		if !ok {
			i = len(inputs)
			index[name] = i
			inputs = append(inputs, flakeInput{name: name, fields: make(map[string]string)})
		}
		if _, duplicate := inputs[i].fields[field]; !duplicate {
			inputs[i].fields[field] = binding.value
		}
	}
	return inputs
}

// flakeInputVersion reports the version of an input written either as a url or
// as the attribute-set form (type, owner, repo, ref, rev, id, path). It
// reports false for an input with neither, such as one that only follows
// another.
func flakeInputVersion(fields map[string]string) (string, bool) {
	if url := fields["url"]; url != "" {
		return parseFlakeURL(url), true
	}
	switch kind := fields["type"]; kind {
	case "github", "gitlab", "sourcehut":
		if fields["owner"] == "" || fields["repo"] == "" {
			return "", false
		}
		if ref := fields["ref"]; ref != "" {
			return ref, true
		}
		if rev := fields["rev"]; rev != "" {
			return rev, true
		}
		return kind + ":" + fields["owner"] + "/" + fields["repo"], true
	case "indirect":
		if fields["id"] == "" {
			return "", false
		}
		return fields["id"], true
	case "path":
		if fields["path"] == "" {
			return "", false
		}
		return "path:" + fields["path"], true
	}
	return "", false
}

// parseFlakeURL extracts version info from a flake URL
func parseFlakeURL(url string) string {
	// Format: github:owner/repo/ref or github:owner/repo
	if strings.HasPrefix(url, "github:") {
		parts := strings.Split(strings.TrimPrefix(url, "github:"), "/")
		const ownerRepoRef = 3 // owner/repo/ref
		if len(parts) >= ownerRepoRef {
			return parts[2]
		}
		return url
	}
	return url
}

// flakeLockParser parses flake.lock files.
type flakeLockParser struct{}

type flakeLock struct {
	Nodes map[string]flakeLockNode `json:"nodes"`
	Root  string                   `json:"root"`
}

type flakeLockNode struct {
	Locked struct {
		Owner       string `json:"owner"`
		Repo        string `json:"repo"`
		Rev         string `json:"rev"`
		Type        string `json:"type"`
		NarHash     string `json:"narHash"`
		Ref         string `json:"ref"`
		LastModifed int64  `json:"lastModified"`
	} `json:"locked"`
	Original struct {
		Owner string `json:"owner"`
		Repo  string `json:"repo"`
		Type  string `json:"type"`
		Ref   string `json:"ref"`
	} `json:"original"`
}

func (p *flakeLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock flakeLock
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency

	for name, node := range lock.Nodes {
		// Skip root node
		if name == lock.Root {
			continue
		}

		// Build dependency name
		depName := name
		if node.Original.Owner != "" && node.Original.Repo != "" {
			depName = node.Original.Owner + "/" + node.Original.Repo
		}

		// Use rev as version, or ref if no rev
		version := node.Locked.Rev
		if version == "" {
			version = node.Locked.Ref
		}

		deps = append(deps, core.Dependency{
			Name:      depName,
			Version:   version,
			Scope:     core.Runtime,
			Integrity: node.Locked.NarHash,
			Direct:    false,
		})
	}

	return &core.Result{Dependencies: deps}, nil
}

// sourcesJSONParser parses niv sources.json files.
type sourcesJSONParser struct{}

type sourcesSource struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Rev    string `json:"rev"`
	Branch string `json:"branch"`
	SHA256 string `json:"sha256"`
}

func (p *sourcesJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var sources map[string]sourcesSource
	if err := json.Unmarshal(content, &sources); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency

	for name, source := range sources {
		// Build dependency name from owner/repo
		depName := name
		if source.Owner != "" && source.Repo != "" {
			depName = source.Owner + "/" + source.Repo
		}

		integrity := ""
		if source.SHA256 != "" {
			integrity = source.SHA256
			if !strings.HasPrefix(integrity, "sha256-") {
				integrity = "sha256-" + integrity
			}
		}

		deps = append(deps, core.Dependency{
			Name:      depName,
			Version:   source.Rev,
			Scope:     core.Runtime,
			Integrity: integrity,
			Direct:    false,
		})
	}

	return &core.Result{Dependencies: deps}, nil
}
