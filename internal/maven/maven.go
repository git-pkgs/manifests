package maven

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/pom"
)

const (
	scopeTest     = "test"
	scopeProvided = "provided"
)

func init() {
	core.Register("maven", core.Manifest, &pomXMLParser{}, core.ExactMatch("pom.xml"))

	// <artifact>-<version>.pom - published POM, as in a Maven repository or vendored jar
	core.Register("maven", core.Manifest, &publishedPOMParser{}, core.SuffixMatch(".pom"))

	// maven-resolved-dependencies.txt - lockfile (mvn dependency:list output)
	core.Register("maven", core.Lockfile, &mavenResolvedDepsParser{}, core.ExactMatch("maven-resolved-dependencies.txt"))

	// maven.graph.json - lockfile (mvn dependency:tree -DoutputType=json output)
	core.Register("maven", core.Lockfile, &mavenGraphJSONParser{}, core.ExactMatch("maven.graph.json"))
}

// pomXMLParser parses pom.xml files. It computes a local-only effective
// POM: when given a filesystem root, parents reachable via <relativePath>
// on disk inside that root are merged so that ${project.version} and
// properties defined in a multi-module root resolve. Nothing is fetched
// over the network and nothing outside fsRoot is read. Anything that would
// need a remote parent or BOM is left as-is and the dependency keeps its
// raw ${...} version.
type pomXMLParser struct{}

func (p *pomXMLParser) Parse(filename string, content []byte) (*core.Result, error) {
	return p.ParseInRoot(filename, content, "")
}

func (p *pomXMLParser) ParseInRoot(filename string, content []byte, fsRoot string) (*core.Result, error) {
	root, err := pom.ParsePOM(content)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	declarations := parsePOMDeclarations(root)

	fetcher := pom.NewLocalFetcherFrom(root, filepath.Dir(filename), fsRoot)
	ep, err := pom.NewResolver(fetcher).ResolvePOM(context.Background(), root, pom.Options{})
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	deps := make([]core.Dependency, 0, len(ep.Dependencies))
	for _, d := range ep.Dependencies {
		if strings.Contains(d.GroupID, "${") && strings.Contains(d.ArtifactID, "${") {
			continue
		}
		deps = append(deps, core.Dependency{
			Name:    d.GroupID + ":" + d.ArtifactID,
			Version: d.Version,
			Scope:   mapScope(d.Scope, d.Optional),
			Direct:  true,
		})
	}

	selfName := ep.GAV.ArtifactID
	if ep.GAV.GroupID != "" {
		selfName = ep.GAV.GroupID + ":" + ep.GAV.ArtifactID
	}
	var licenses []string
	var licenseFile string
	for _, license := range ep.Licenses {
		if name := strings.TrimSpace(license.Name); name != "" {
			licenses = append(licenses, name)
		}
		if licenseFile == "" {
			licenseFile = relativeLicensePath(license.URL)
		}
	}
	return &core.Result{
		Name:         selfName,
		Version:      ep.GAV.Version,
		Licenses:     licenses,
		LicenseFile:  licenseFile,
		Dependencies: deps,
		Declarations: declarations,
		Replacements: pomRelocation(ep),
	}, nil
}

// publishedPOMParser skips the relativePath walk, since a published POM's parent lives in the repository.
type publishedPOMParser struct{}

func (p *publishedPOMParser) Parse(filename string, content []byte) (*core.Result, error) {
	return (&pomXMLParser{}).ParseInRoot(filename, content, "")
}

var pomPropertyRegex = regexp.MustCompile(`\$\{([^}]+)\}`)

// pomRelocation reports a <distributionManagement><relocation> as a replacement of the POM's own coordinates.
func pomRelocation(ep *pom.EffectivePOM) []core.Replacement {
	if ep.Relocation == nil || ep.GAV.GroupID == "" || ep.GAV.ArtifactID == "" {
		return nil
	}
	interpolate := func(value string) string {
		return pomPropertyRegex.ReplaceAllStringFunc(strings.TrimSpace(value), func(ref string) string {
			if v, ok := ep.Properties[ref[2:len(ref)-1]]; ok {
				return v
			}
			return ref
		})
	}
	relocation := pom.Relocation{
		GroupID:    interpolate(ep.Relocation.GroupID),
		ArtifactID: interpolate(ep.Relocation.ArtifactID),
		Version:    interpolate(ep.Relocation.Version),
	}
	target := relocation.Target(ep.GAV)
	if target == ep.GAV {
		return nil
	}
	return []core.Replacement{{
		Name:               ep.GAV.GroupID + ":" + ep.GAV.ArtifactID,
		Version:            ep.GAV.Version,
		ReplacementName:    target.GroupID + ":" + target.ArtifactID,
		ReplacementVersion: target.Version,
		Location:           "distributionManagement/relocation",
	}}
}

func relativeLicensePath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, "${") || filepath.IsAbs(value) ||
		strings.Contains(value, "://") || strings.HasPrefix(value, "//") {
		return ""
	}
	base := strings.ToLower(filepath.Base(value))
	if strings.Contains(base, "license") ||
		strings.Contains(base, "licence") ||
		strings.Contains(base, "copying") ||
		strings.Contains(base, "notice") {
		return value
	}
	return ""
}

func mapScope(scope string, optional bool) core.Scope {
	if optional {
		return core.Optional
	}
	switch strings.ToLower(scope) {
	case scopeTest:
		return core.Test
	default:
		return core.Runtime
	}
}

// mavenResolvedDepsParser parses maven-resolved-dependencies.txt files (mvn dependency:list output).
type mavenResolvedDepsParser struct{}

// Match lines like: org.group:artifact:jar:version:scope
// Format: group:artifact:type:version:scope or group:artifact:type:classifier:version:scope
var mavenResolvedDepRegex = regexp.MustCompile(`^\s*([a-zA-Z0-9._-]+):([a-zA-Z0-9._-]+):[a-z-]+:([^:]+):([a-z]+)`)

var ansiEscapeRegex = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func (p *mavenResolvedDepsParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	seen := make(map[string]bool)
	lines := strings.Split(string(content), "\n")

	for _, line := range lines {
		// Strip ANSI escape codes
		line = stripANSI(line)

		if match := mavenResolvedDepRegex.FindStringSubmatch(line); match != nil {
			groupID := match[1]
			artifactID := match[2]
			version := match[3]
			scopeStr := match[4]

			name := groupID + ":" + artifactID

			if seen[name] {
				continue
			}
			seen[name] = true

			scope := core.Runtime
			switch scopeStr {
			case scopeTest:
				scope = core.Test
			case scopeProvided:
				scope = core.Runtime
			case "runtime":
				scope = core.Runtime
			}

			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   scope,
				Direct:  false,
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// stripANSI removes ANSI escape codes from a string.
func stripANSI(s string) string {
	return ansiEscapeRegex.ReplaceAllString(s, "")
}

// mavenGraphJSONParser parses maven.graph.json files (mvn dependency:tree -DoutputType=json output).
type mavenGraphJSONParser struct{}

type mavenGraphNode struct {
	GroupID    string           `json:"groupId"`
	ArtifactID string           `json:"artifactId"`
	Version    string           `json:"version"`
	Scope      string           `json:"scope"`
	Children   []mavenGraphNode `json:"children"`
}

func (p *mavenGraphJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var root mavenGraphNode
	if err := json.Unmarshal(content, &root); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	seen := make(map[string]bool)

	// Collect all children (skip the root which is the project itself)
	collectMavenGraphDeps(&deps, seen, root.Children)

	return &core.Result{Dependencies: deps}, nil
}

func collectMavenGraphDeps(deps *[]core.Dependency, seen map[string]bool, nodes []mavenGraphNode) {
	for _, node := range nodes {
		name := node.GroupID + ":" + node.ArtifactID

		if !seen[name] {
			seen[name] = true

			scope := core.Runtime
			switch strings.ToLower(node.Scope) {
			case scopeTest:
				scope = core.Test
			case scopeProvided:
				scope = core.Optional
			}

			*deps = append(*deps, core.Dependency{
				Name:    name,
				Version: node.Version,
				Scope:   scope,
				Direct:  false,
			})
		}

		// Recursively collect children
		if len(node.Children) > 0 {
			collectMavenGraphDeps(deps, seen, node.Children)
		}
	}
}
