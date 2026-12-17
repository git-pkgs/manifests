package elm

import (
	"encoding/json"
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("elm", core.Manifest, &elmJSONParser{}, core.ExactMatch("elm.json"))
	core.Register("elm", core.Manifest, &elmPackageJSONParser{}, core.ExactMatch("elm-package.json"))
}

// elmJSONParser parses elm.json files (Elm 0.19+).
type elmJSONParser struct{}

type elmJSON struct {
	Name             string          `json:"name"`
	Version          string          `json:"version"`
	License          string          `json:"license"`
	Dependencies     json.RawMessage `json:"dependencies"`
	TestDependencies json.RawMessage `json:"test-dependencies"`
}

type elmDependencies struct {
	Direct   map[string]string `json:"direct"`
	Indirect map[string]string `json:"indirect"`
}

func (p *elmJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var elm elmJSON
	if err := json.Unmarshal(content, &elm); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	deps, err := parseElmDependencies(elm.Dependencies, core.Runtime)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	testDeps, err := parseElmDependencies(elm.TestDependencies, core.Test)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	deps = append(deps, testDeps...)

	return &core.Result{
		Name:         elm.Name,
		Version:      elm.Version,
		Licenses:     declaredLicense(elm.License),
		Dependencies: deps,
	}, nil
}

func parseElmDependencies(content json.RawMessage, scope core.Scope) ([]core.Dependency, error) {
	if len(content) == 0 || string(content) == "null" {
		return nil, nil
	}

	var shape map[string]json.RawMessage
	if err := json.Unmarshal(content, &shape); err != nil {
		return nil, err
	}
	_, hasDirect := shape["direct"]
	_, hasIndirect := shape["indirect"]
	if hasDirect || hasIndirect {
		var groups elmDependencies
		if err := json.Unmarshal(content, &groups); err != nil {
			return nil, err
		}
		deps := make([]core.Dependency, 0, len(groups.Direct)+len(groups.Indirect))
		deps = appendElmDependencies(deps, groups.Direct, scope, true)
		deps = appendElmDependencies(deps, groups.Indirect, scope, false)
		return deps, nil
	}

	var packages map[string]string
	if err := json.Unmarshal(content, &packages); err != nil {
		return nil, err
	}
	return appendElmDependencies(nil, packages, scope, true), nil
}

func appendElmDependencies(deps []core.Dependency, packages map[string]string, scope core.Scope, direct bool) []core.Dependency {
	for name, version := range packages {
		deps = append(deps, core.Dependency{
			Name:        name,
			Version:     version,
			Scope:       scope,
			Direct:      direct,
			DirectKnown: true,
		})
	}
	return deps
}

// elmPackageJSONParser parses elm-package.json files (Elm 0.18 and earlier).
type elmPackageJSONParser struct{}

type elmPackageJSON struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	License      string            `json:"license"`
	Dependencies map[string]string `json:"dependencies"`
}

func (p *elmPackageJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var elm elmPackageJSON
	if err := json.Unmarshal(content, &elm); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency

	for name, version := range elm.Dependencies {
		deps = append(deps, core.Dependency{
			Name:        name,
			Version:     version,
			Scope:       core.Runtime,
			Direct:      true,
			DirectKnown: true,
		})
	}

	return &core.Result{
		Name:         elm.Name,
		Version:      elm.Version,
		Licenses:     declaredLicense(elm.License),
		Dependencies: deps,
	}, nil
}

func declaredLicense(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
