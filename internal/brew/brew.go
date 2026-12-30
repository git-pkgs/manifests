package brew

import (
	"encoding/json"
	"github.com/git-pkgs/manifests/internal/core"
	"maps"
	"regexp"
	"slices"
	"strings"
)

func init() {
	core.Register("brew", core.Manifest, &brewfileParser{}, core.ExactMatch("Brewfile"))
	core.Register("brew", core.Lockfile, &brewfileLockParser{}, core.ExactMatch("Brewfile.lock.json"))
}

// brewfileParser parses Brewfile (manifest).
type brewfileParser struct{}

var (
	// brew "name" or brew "name", args
	brewFormulaRegex = regexp.MustCompile(`^\s*brew\s+["']([^"']+)["']`)
	// cask "name"
	brewCaskRegex = regexp.MustCompile(`^\s*cask\s+["']([^"']+)["']`)
	// tap "owner/repo"
	brewTapRegex = regexp.MustCompile(`^\s*tap\s+["']([^"']+)["']`)
)

func (p *brewfileParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	lines := strings.Split(string(content), "\n")

	for _, line := range lines {
		// Skip comments
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		if match := brewFormulaRegex.FindStringSubmatch(line); match != nil {
			deps = append(deps, core.Dependency{
				Name:   match[1],
				Scope:  core.Runtime,
				Direct: true,
			})
		} else if match := brewCaskRegex.FindStringSubmatch(line); match != nil {
			deps = append(deps, core.Dependency{
				Name:   match[1],
				Scope:  core.Runtime,
				Direct: true,
			})
		} else if match := brewTapRegex.FindStringSubmatch(line); match != nil {
			deps = append(deps, core.Dependency{
				Name:   match[1],
				Scope:  core.Runtime,
				Direct: true,
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// brewfileLockParser parses Brewfile.lock.json.
type brewfileLockParser struct{}

type brewfileLock struct {
	Entries struct {
		Brew map[string]brewLockEntry `json:"brew"`
		Cask map[string]brewLockEntry `json:"cask"`
		Tap  map[string]brewLockEntry `json:"tap"`
	} `json:"entries"`
}

type brewLockEntry struct {
	Version string     `json:"version"`
	Bottle  brewBottle `json:"bottle"`
}

// brewBottle lists the prebuilt archives of a formula by platform tag.
type brewBottle struct {
	Files map[string]struct {
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

// UnmarshalJSON accepts the false that stands for a formula without a bottle.
func (b *brewBottle) UnmarshalJSON(data []byte) error {
	if string(data) == "false" {
		return nil
	}
	type bottle brewBottle
	return json.Unmarshal(data, (*bottle)(b))
}

func (p *brewfileLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock brewfileLock
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency

	for name, entry := range lock.Entries.Brew {
		dep := core.Dependency{
			Name:    name,
			Version: entry.Version,
			Scope:   core.Runtime,
			Direct:  true,
		}
		for _, platform := range slices.Sorted(maps.Keys(entry.Bottle.Files)) {
			digest := entry.Bottle.Files[platform].SHA256
			if digest == "" {
				continue
			}
			if dep.Integrity == "" {
				dep.Integrity = "sha256-" + digest
			}
			dep.Artifacts = append(dep.Artifacts, core.ArtifactIntegrity{Artifact: platform, Algorithm: "sha256", Digest: digest})
		}
		deps = append(deps, dep)
	}

	for name, entry := range lock.Entries.Cask {
		deps = append(deps, core.Dependency{
			Name:    name,
			Version: entry.Version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}

	return &core.Result{Dependencies: deps}, nil
}
