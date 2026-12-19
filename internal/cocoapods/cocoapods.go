package cocoapods

import (
	"github.com/git-pkgs/manifests/internal/core"
	"regexp"
	"strings"
)

func init() {
	core.Register("cocoapods", core.Manifest, &podfileParser{}, core.ExactMatch("Podfile"))
	core.Register("cocoapods", core.Lockfile, &podfileLockParser{}, core.ExactMatch("Podfile.lock"))
	core.Register("cocoapods", core.Manifest, &podspecParser{}, core.SuffixMatch(".podspec"))
}

// podfileParser parses Podfile manifest files.
type podfileParser struct{}

var (
	// pod "name" or pod "name", "version" or pod "name", "~> 1.0"
	podRegex = regexp.MustCompile(`^\s*pod\s+["']([^"']+)["'](?:\s*,\s*["']([^"']+)["'])?`)
	// target "name" do
	podTargetRegex = regexp.MustCompile(`^\s*target\s+["']([^"']+)["']\s+do`)
)

func (p *podfileParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	lines := strings.Split(string(content), "\n")

	inTestTarget := false

	for _, line := range lines {
		// Skip comments
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		// Track test targets
		if match := podTargetRegex.FindStringSubmatch(line); match != nil {
			name := strings.ToLower(match[1])
			inTestTarget = strings.Contains(name, "test")
			continue
		}

		if strings.TrimSpace(line) == "end" {
			inTestTarget = false
			continue
		}

		if match := podRegex.FindStringSubmatch(line); match != nil {
			const versionGroup = 2
			name := match[1]
			version := ""
			if len(match) > versionGroup {
				version = match[versionGroup]
			}

			scope := core.Runtime
			if inTestTarget {
				scope = core.Test
			}

			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   scope,
				Direct:  true,
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// podfileLockParser parses Podfile.lock files.
type podfileLockParser struct{}

var (
	// PODS section entry: "  - Name (version):" or "  - Name (version)"
	podLockEntryRegex = regexp.MustCompile(`^\s+-\s+([^(]+)\s+\(([^)]+)\)`)
	// SPEC CHECKSUMS entry: "  Name: hash"
	podChecksumRegex = regexp.MustCompile(`^\s+([^:]+):\s+([a-f0-9]+)$`)
)

func (p *podfileLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	lines := strings.Split(string(content), "\n")

	var deps []core.Dependency
	checksums := make(map[string]string)
	directDeps := make(map[string]bool)
	section := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect sections
		switch trimmed {
		case "PODS:":
			section = "pods"
			continue
		case "DEPENDENCIES:":
			section = "deps"
			continue
		case "SPEC CHECKSUMS:":
			section = "checksums"
			continue
		case "EXTERNAL SOURCES:", "CHECKOUT OPTIONS:", "COCOAPODS:":
			section = ""
			continue
		}

		if section == "pods" && strings.HasPrefix(line, "  -") && !strings.HasPrefix(line, "    -") {
			// Top-level pod entry
			if match := podLockEntryRegex.FindStringSubmatch(line); match != nil {
				name := strings.TrimSpace(match[1])
				version := match[2]
				deps = append(deps, core.Dependency{
					Name:    name,
					Version: version,
					Scope:   core.Runtime,
					Direct:  false,
				})
			}
		}

		if section == "deps" && strings.HasPrefix(line, "  -") {
			// Direct dependency entry
			name := strings.TrimPrefix(trimmed, "- ")
			// Remove version constraint and other suffixes
			if idx := strings.Index(name, " "); idx > 0 {
				name = name[:idx]
			}
			if idx := strings.Index(name, "("); idx > 0 {
				name = strings.TrimSpace(name[:idx])
			}
			directDeps[name] = true
		}

		if section == "checksums" {
			if match := podChecksumRegex.FindStringSubmatch(line); match != nil {
				checksums[match[1]] = match[2]
			}
		}
	}

	// Update direct status and integrity
	for i := range deps {
		name := deps[i].Name
		// Handle subspecs: "Pod/Subspec" -> check for "Pod"
		baseName := name
		if idx := strings.Index(name, "/"); idx > 0 {
			baseName = name[:idx]
		}
		deps[i].Direct = directDeps[name] || directDeps[baseName]
		deps[i].DirectKnown = len(directDeps) > 0

		if hash, ok := checksums[baseName]; ok {
			deps[i].Integrity = "sha1-" + hash
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// podspecParser parses .podspec files.
type podspecParser struct{}

var (
	// s.dependency "Name" or s.dependency "Name", "version"
	podspecDepRegex = regexp.MustCompile(`\.dependency\s+["']([^"']+)["'](?:\s*,\s*["']([^"']+)["'])?`)
	// s.name = "Name" or spec.name = 'Name'
	podspecNameRegex = regexp.MustCompile(`\.name\s*=\s*["']([^"']+)["']`)
	// s.version = "1.0.0"
	podspecVersionRegex = regexp.MustCompile(`\.version\s*=\s*["']([^"']+)["']`)
	// s.license = "MIT"
	podspecLicenseRegex = regexp.MustCompile(`\.license\s*=\s*["']([^"']+)["']`)
	// s.license = { :type => "MIT", :file => "LICENSE" }
	podspecLicenseHashRegex = regexp.MustCompile(`(?s)\.license\s*=\s*\{([^}]*)\}`)
	podspecLicenseTypeRegex = regexp.MustCompile(`(?::type|["']type["']|\btype)\s*(?:=>|:)\s*["']([^"']+)["']`)
	podspecLicenseFileRegex = regexp.MustCompile(`(?::file|["']file["']|\bfile)\s*(?:=>|:)\s*["']([^"']+)["']`)
	podspecPrepareRegex     = regexp.MustCompile(`(?m)^[\t ]*\w+\.prepare_command[\t ]*=[\t ]*(?:("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')|<<[-~]?["']?(\w+)["']?)[\t ]*(?:#.*)?\r?$`)
)

func podspecScripts(text string) map[string][]string {
	var scripts map[string][]string
	for {
		match := podspecPrepareRegex.FindStringSubmatchIndex(text)
		if match == nil {
			break
		}
		literal := ""
		if match[2] >= 0 {
			literal = text[match[2]:match[3]]
		}
		delimiter := ""
		if match[4] >= 0 {
			delimiter = text[match[4]:match[5]]
		}
		text = text[match[1]:]
		if literal != "" {
			core.AddScript(&scripts, "prepare_command", literal[1:len(literal)-1])
			continue
		}
		text = strings.TrimPrefix(text, "\n")
		end := regexp.MustCompile(`(?m)^[\t ]*` + regexp.QuoteMeta(delimiter) + `[\t ]*\r?$`).FindStringIndex(text)
		if end == nil {
			break
		}
		core.AddScript(&scripts, "prepare_command", text[:end[0]])
		text = text[end[1]:]
	}
	return scripts
}

func (p *podspecParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	text := string(content)

	var selfName, selfVersion string
	if m := podspecNameRegex.FindStringSubmatch(text); m != nil {
		selfName = m[1]
	}
	if m := podspecVersionRegex.FindStringSubmatch(text); m != nil {
		selfVersion = m[1]
	}
	var licenses []string
	var licenseFile string
	if m := podspecLicenseRegex.FindStringSubmatch(text); m != nil {
		licenses = []string{m[1]}
	} else if hash := podspecLicenseHashRegex.FindStringSubmatch(text); hash != nil {
		if m := podspecLicenseTypeRegex.FindStringSubmatch(hash[1]); m != nil {
			licenses = []string{m[1]}
		}
		if m := podspecLicenseFileRegex.FindStringSubmatch(hash[1]); m != nil {
			licenseFile = m[1]
		}
	}

	for _, match := range podspecDepRegex.FindAllStringSubmatch(text, -1) {
		const versionGroup = 2
		name := match[1]
		version := ""
		if len(match) > versionGroup {
			version = match[versionGroup]
		}
		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}

	return &core.Result{
		Name:         selfName,
		Version:      selfVersion,
		Licenses:     licenses,
		LicenseFile:  licenseFile,
		Scripts:      podspecScripts(text),
		Dependencies: deps,
	}, nil
}
