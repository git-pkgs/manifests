package julia

import (
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"
)

func init() {
	core.Register("julia", core.Manifest, &juliaProjectParser{}, core.ExactMatch("Project.toml"))
	core.Register("julia", core.Lockfile, &juliaManifestParser{}, core.ExactMatch("Manifest.toml"))
	core.Register("julia", core.Manifest, &juliaRequireParser{}, core.ExactMatch("REQUIRE"))
}

const (
	juliaDepPrefix = "[[deps."
	// Manifests written by Julia 1.6 and earlier have no deps table.
	juliaV1DepPrefix = "[["
)

func packageURL(name, version, uuid string) string {
	if uuid == "" {
		return ""
	}
	return purl.New("julia", "", name, version, map[string]string{"uuid": uuid}).String()
}

// extractJuliaDepName extracts name from [[deps.Name]], or from [[Name]] in
// the format Julia 1.6 and earlier wrote.
func extractJuliaDepName(line string) (string, bool) {
	prefix := juliaDepPrefix
	if !strings.HasPrefix(line, prefix) {
		prefix = juliaV1DepPrefix
		if !strings.HasPrefix(line, prefix) {
			return "", false
		}
	}
	end := strings.IndexByte(line, ']')
	if end < len(prefix) {
		return "", false
	}
	return line[len(prefix):end], true
}

// UUIDs, versions and tree hashes in Pkg manifests are quoted scalars.
func fieldValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 2 || (value[0] != '"' && value[0] != '\'') {
		return ""
	}
	end := strings.IndexByte(value[1:], value[0])
	if end < 0 {
		return ""
	}
	return value[1 : end+1]
}

// juliaProjectParser parses Julia Project.toml files.
type juliaProjectParser struct{}

type juliaProject struct {
	Name    string            `toml:"name"`
	Version string            `toml:"version"`
	Deps    map[string]string `toml:"deps"`
	Compat  map[string]string `toml:"compat"`
}

func (p *juliaProjectParser) Parse(filename string, content []byte) (*core.Result, error) {
	var project juliaProject
	if err := toml.Unmarshal(content, &project); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency

	for name, uuid := range project.Deps {
		version := ""
		if v, ok := project.Compat[name]; ok {
			version = v
		}

		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			PURL:    packageURL(name, "", uuid),
			Scope:   core.Runtime,
			Direct:  true,
		})
	}

	return &core.Result{Name: project.Name, Version: project.Version, Dependencies: deps}, nil
}

// juliaManifestParser scans the dependency tables in Julia Manifest.toml files.
type juliaManifestParser struct{}

func (p *juliaManifestParser) Parse(filename string, content []byte) (*core.Result, error) {
	text := string(content)
	deps := make([]core.Dependency, 0, core.EstimateDeps(len(content)))

	var current core.Dependency
	var uuid, gitSHA string
	finishDep := func() {
		if current.Name == "" {
			return
		}
		if current.Version == "" {
			current.Version = gitSHA
		}
		current.PURL = packageURL(current.Name, current.Version, uuid)
		deps = append(deps, current)
		current = core.Dependency{}
		uuid, gitSHA = "", ""
	}

	core.ForEachLine(text, func(line string) bool {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			// A nested table such as [deps.Name.weakdeps] contains references
			// to other packages, not fields of the current dependency.
			finishDep()
			if name, ok := extractJuliaDepName(line); ok {
				current = core.Dependency{Name: name, Scope: core.Runtime}
			}
			return true
		}

		if current.Name != "" {
			key, value, _ := strings.Cut(line, "=")
			switch strings.TrimSpace(key) {
			case "uuid":
				uuid = fieldValue(value)
			case "version":
				current.Version = fieldValue(value)
			case "git-tree-sha1":
				gitSHA = fieldValue(value)
			}
		}
		return true
	})

	finishDep()

	return &core.Result{Dependencies: deps}, nil
}

// juliaRequireParser parses legacy Julia REQUIRE files.
type juliaRequireParser struct{}

func (p *juliaRequireParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency

	core.ForEachLine(string(content), func(line string) bool {
		// Skip empty lines
		if len(line) == 0 {
			return true
		}

		// Skip comments
		if line[0] == '#' {
			return true
		}

		// Skip lines starting with whitespace or dash (continuation/list items)
		if line[0] == ' ' || line[0] == '\t' || line[0] == '-' {
			return true
		}

		// Handle platform-specific deps: @osx Homebrew
		const nameAndVersion = 2
		if line[0] == '@' {
			// Skip platform marker and get the rest
			parts := strings.Fields(line)
			if len(parts) >= nameAndVersion {
				line = strings.Join(parts[1:], " ")
			} else {
				return true
			}
		}

		// Parse: PackageName [version [max_version]]
		parts := strings.Fields(line)
		if len(parts) == 0 {
			return true
		}

		name := parts[0]
		version := ""
		if len(parts) >= nameAndVersion {
			// Version can be single (0.3.4) or range (0.12 0.15)
			if len(parts) == nameAndVersion {
				version = parts[1]
			} else {
				// Range: min max
				version = parts[1] + " " + parts[2]
			}
		}

		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
		return true
	})

	return &core.Result{Dependencies: deps}, nil
}
