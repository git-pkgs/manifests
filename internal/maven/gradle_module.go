package maven

import (
	"encoding/json"
	"errors"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("maven", core.Manifest, &gradleModuleParser{}, core.CustomMatch(gradleModuleMatcher))
}

// gradleModuleMatcher matches <artifact>-<version>.module and build/publications/<name>/module.json.
func gradleModuleMatcher(filename string) bool {
	slashed := filepath.ToSlash(filename)
	base := path.Base(slashed)
	if base == "module.json" {
		return path.Base(path.Dir(path.Dir(slashed))) == "publications"
	}
	stem, ok := strings.CutSuffix(base, ".module")
	if !ok {
		return false
	}
	// The hyphen before the version keeps out Drupal's PHP *.module files.
	for i := 1; i+1 < len(stem); i++ {
		if stem[i] == '-' && stem[i+1] >= '0' && stem[i+1] <= '9' {
			return true
		}
	}
	return false
}

type gradleModuleParser struct{}

type gradleModule struct {
	FormatVersion string `json:"formatVersion"`
	Component     struct {
		URL     string `json:"url"`
		Group   string `json:"group"`
		Module  string `json:"module"`
		Version string `json:"version"`
	} `json:"component"`
	Variants []gradleModuleVariant `json:"variants"`
}

type gradleModuleVariant struct {
	Name        string                   `json:"name"`
	AvailableAt *gradleModuleAvailableAt `json:"available-at"`
	Deps        []gradleModuleDependency `json:"dependencies"`
	Constraints []gradleModuleDependency `json:"dependencyConstraints"`
}

type gradleModuleAvailableAt struct {
	Group   string `json:"group"`
	Module  string `json:"module"`
	Version string `json:"version"`
}

type gradleModuleDependency struct {
	Group        string              `json:"group"`
	Module       string              `json:"module"`
	Version      gradleModuleVersion `json:"version"`
	Capabilities []struct {
		Group string `json:"group"`
		Name  string `json:"name"`
	} `json:"requestedCapabilities"`
}

type gradleModuleVersion struct {
	Strictly string `json:"strictly"`
	Requires string `json:"requires"`
	Prefers  string `json:"prefers"`
}

// String follows Gradle's precedence of strictly over requires over prefers.
func (v gradleModuleVersion) String() string {
	for _, version := range []string{v.Strictly, v.Requires, v.Prefers} {
		if version = strings.TrimSpace(version); version != "" {
			return version
		}
	}
	return ""
}

func (p *gradleModuleParser) Parse(filename string, content []byte) (*core.Result, error) {
	var module gradleModule
	if err := json.Unmarshal(content, &module); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	if module.FormatVersion == "" {
		return nil, &core.ParseError{Filename: filename, Err: errors.New("missing formatVersion")}
	}

	var declarations []core.Declaration
	var deps []core.Dependency
	index := make(map[string]int)
	for _, variant := range module.Variants {
		scope := core.Runtime
		if strings.HasPrefix(variant.Name, "testFixtures") {
			scope = core.Test
		}
		prefix := "variants/" + url.PathEscape(variant.Name)
		if at := variant.AvailableAt; at != nil {
			appendMavenDeclaration(&declarations, prefix+"/available-at", at.Group, at.Module, at.Version, scope, "")
		}
		for _, dep := range variant.Deps {
			name := appendMavenDeclaration(&declarations, prefix+"/dependencies", dep.Group, dep.Module, dep.Version.String(), scope, "", dep.capabilities()...)
			if name == "" {
				continue
			}
			if i, ok := index[name]; ok {
				// A dependency is test only when every variant that lists it is.
				if scope == core.Runtime {
					deps[i].Scope = core.Runtime
				}
				continue
			}
			index[name] = len(deps)
			deps = append(deps, core.Dependency{Name: name, Version: dep.Version.String(), Scope: scope, Direct: true})
		}
		for _, constraint := range variant.Constraints {
			appendMavenDeclaration(&declarations, prefix+"/dependencyConstraints", constraint.Group, constraint.Module, constraint.Version.String(), scope, "", constraint.capabilities()...)
		}
	}

	result := &core.Result{Dependencies: deps, Declarations: declarations}
	// A url means this file is one part of the component it names.
	if module.Component.URL == "" && module.Component.Group != "" && module.Component.Module != "" {
		result.Name = module.Component.Group + ":" + module.Component.Module
		result.Version = module.Component.Version
	}
	return result, nil
}

func (d gradleModuleDependency) capabilities() []string {
	var capabilities []string
	for _, capability := range d.Capabilities {
		capabilities = append(capabilities, capability.Group+":"+capability.Name)
	}
	return capabilities
}
