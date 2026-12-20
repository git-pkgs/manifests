package nuget

import (
	"encoding/json"
	"encoding/xml"
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("nuget", core.Manifest, &csprojParser{}, core.SuffixMatch(".csproj"))
	core.Register("nuget", core.Manifest, &csprojParser{}, core.SuffixMatch(".vbproj"))
	core.Register("nuget", core.Manifest, &csprojParser{}, core.SuffixMatch(".fsproj"))
	core.Register("nuget", core.Manifest, &nuspecParser{}, core.SuffixMatch(".nuspec"))
	core.Register("nuget", core.Manifest, &packagesConfigParser{}, core.ExactMatch("packages.config"))
	core.Register("nuget", core.Manifest, &centralPackagesParser{}, core.ExactMatch("Directory.Packages.props"))
	core.Register("nuget", core.Lockfile, &packagesLockParser{}, core.ExactMatch("packages.lock.json"))
	core.Register("nuget", core.Lockfile, &paketLockParser{}, core.ExactMatch("paket.lock"))
	core.Register("nuget", core.Lockfile, &projectAssetsParser{}, core.ExactMatch("project.assets.json"))

	// Project.json - manifest (legacy DNX/ASP.NET 5 format)
	core.Register("nuget", core.Manifest, &projectJSONParser{}, core.ExactMatch("project.json", "Project.json"))

	// *.deps.json - lockfile (.NET Core runtime deps)
	core.Register("nuget", core.Lockfile, &depsJSONParser{}, core.SuffixMatch(".deps.json"))

	// Project.lock.json - lockfile (legacy DNX format)
	core.Register("nuget", core.Lockfile, &projectLockJSONParser{}, core.ExactMatch("project.lock.json", "Project.lock.json"))
}

// csprojParser parses *.csproj, *.vbproj, *.fsproj files.
type csprojParser struct{}

type csprojProject struct {
	PropertyGroups []csprojPropertyGroup `xml:"PropertyGroup"`
	ItemGroups     []csprojItemGroup     `xml:"ItemGroup"`
	Targets        []csprojTarget        `xml:"Target"`
}

type csprojTarget struct {
	Name string `xml:"Name,attr"`
	Exec []struct {
		Command string `xml:"Command,attr"`
	} `xml:"Exec"`
}

type csprojPropertyGroup struct {
	AssemblyName   string `xml:"AssemblyName"`
	PackageID      string `xml:"PackageId"`
	Version        string `xml:"Version"`
	PreBuildEvent  string `xml:"PreBuildEvent"`
	PostBuildEvent string `xml:"PostBuildEvent"`
}

type csprojItemGroup struct {
	Condition         string                  `xml:"Condition,attr"`
	PackageRefs       []csprojPackageRef      `xml:"PackageReference"`
	PackageVersions   []centralPackageVersion `xml:"PackageVersion"`
	GlobalPackageRefs []centralPackageVersion `xml:"GlobalPackageReference"`
	References        []csprojReference       `xml:"Reference"`
}

type csprojPackageRef struct {
	Include             string `xml:"Include,attr"`
	Update              string `xml:"Update,attr"`
	Condition           string `xml:"Condition,attr"`
	Version             string `xml:"Version,attr"`
	VerElem             string `xml:"Version"`
	VersionOverride     string `xml:"VersionOverride,attr"`
	VersionOverrideElem string `xml:"VersionOverride"`
}

type centralPackageVersion struct {
	Include   string `xml:"Include,attr"`
	Update    string `xml:"Update,attr"`
	Condition string `xml:"Condition,attr"`
	Version   string `xml:"Version,attr"`
	VerElem   string `xml:"Version"`
}

type csprojReference struct {
	Include  string `xml:"Include,attr"`
	HintPath string `xml:"HintPath"`
}

// appendNuGetDeclaration records a NuGet package reference at a
// case-insensitive logical location.
func appendNuGetDeclaration(
	declarations *[]core.Declaration,
	locations map[string]int,
	prefix, name, version string,
	scope core.Scope,
) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	location := core.NextLocation(locations, prefix+"/"+url.PathEscape(strings.ToLower(name)))
	*declarations = append(*declarations, core.Declaration{
		Name:     name,
		Version:  strings.TrimSpace(version),
		Scope:    scope,
		Direct:   true,
		Location: location,
	})
}

// packageReferenceName returns the Include or Update identity of a project
// package reference.
func packageReferenceName(ref csprojPackageRef) string {
	if ref.Include != "" {
		return ref.Include
	}
	return ref.Update
}

// packageReferenceVersion returns the effective inline version declaration,
// preferring VersionOverride over Version.
func packageReferenceVersion(ref csprojPackageRef) string {
	for _, version := range []string{ref.VersionOverride, ref.VersionOverrideElem, ref.Version, ref.VerElem} {
		if version = strings.TrimSpace(version); version != "" {
			return version
		}
	}
	return ""
}

// packageReferenceDependencyVersion returns the version syntax historically
// exposed through Dependencies for a project package reference.
func packageReferenceDependencyVersion(ref csprojPackageRef) string {
	if ref.Version != "" {
		return ref.Version
	}
	return strings.TrimSpace(ref.VerElem)
}

// collectPackageReferences adds project PackageReference dependencies and
// declarations from one item group.
func collectPackageReferences(
	group csprojItemGroup,
	deps *[]core.Dependency,
	declarations *[]core.Declaration,
	seen map[string]bool,
	locations map[string]int,
) {
	prefix := "package-references"
	if condition := strings.TrimSpace(group.Condition); condition != "" {
		prefix += "/" + url.PathEscape(condition)
	}
	for _, ref := range group.PackageRefs {
		name := packageReferenceName(ref)
		if name == "" {
			continue
		}
		version := packageReferenceVersion(ref)
		refPrefix := prefix
		if condition := strings.TrimSpace(ref.Condition); condition != "" {
			refPrefix += "/" + url.PathEscape(condition)
		}
		appendNuGetDeclaration(declarations, locations, refPrefix, name, version, core.Runtime)
		if ref.Include == "" {
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		*deps = append(*deps, core.Dependency{
			Name:    name,
			Version: packageReferenceDependencyVersion(ref),
			Scope:   core.Runtime,
			Direct:  true,
		})
	}
}

// collectAssemblyReferences adds legacy project Reference dependencies from
// one item group.
func collectAssemblyReferences(group csprojItemGroup, deps *[]core.Dependency, seen map[string]bool) {
	for _, ref := range group.References {
		if ref.Include == "" {
			continue
		}

		// Parse Include attribute: "Name, Version=x.x.x.x, Culture=neutral, ..."
		name, version := parseReferenceInclude(ref.Include)
		if name == "" || seen[name] || isSystemAssembly(name) {
			continue
		}
		seen[name] = true
		*deps = append(*deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}
}

func (p *csprojParser) Parse(filename string, content []byte) (*core.Result, error) {
	var project csprojProject
	if err := xml.Unmarshal(content, &project); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	seen := make(map[string]bool)
	locations := make(map[string]int)

	for _, group := range project.ItemGroups {
		collectPackageReferences(group, &deps, &declarations, seen, locations)
		collectAssemblyReferences(group, &deps, seen)
	}

	// Default project name is the filename stem; PackageId or AssemblyName
	// override it when present.
	base := filepath.Base(filename)
	selfName := strings.TrimSuffix(base, filepath.Ext(base))
	var selfVersion string
	var scripts map[string][]string
	for _, pg := range project.PropertyGroups {
		core.AddScript(&scripts, "PreBuildEvent", pg.PreBuildEvent)
		core.AddScript(&scripts, "PostBuildEvent", pg.PostBuildEvent)
		if pg.PackageID != "" {
			selfName = pg.PackageID
		} else if pg.AssemblyName != "" {
			selfName = pg.AssemblyName
		}
		if pg.Version != "" {
			selfVersion = pg.Version
		}
	}
	for _, target := range project.Targets {
		for _, exec := range target.Exec {
			core.AddScript(&scripts, "Target/"+url.PathEscape(target.Name), exec.Command)
		}
	}

	return &core.Result{
		Name:         selfName,
		Version:      selfVersion,
		Scripts:      scripts,
		Dependencies: deps,
		Declarations: declarations,
	}, nil
}

// centralPackagesParser parses Directory.Packages.props files used by NuGet
// central package management.
type centralPackagesParser struct{}

// collectCentralPackageItems records package versions or global package
// references from one central package item group.
func collectCentralPackageItems(
	items []centralPackageVersion,
	groupCondition, prefix string,
	scope core.Scope,
	deps *[]core.Dependency,
	declarations *[]core.Declaration,
	locations map[string]int,
) {
	if condition := strings.TrimSpace(groupCondition); condition != "" {
		prefix += "/" + url.PathEscape(condition)
	}
	for _, pkg := range items {
		name := pkg.Include
		if name == "" {
			name = pkg.Update
		}
		version := pkg.Version
		if version == "" {
			version = strings.TrimSpace(pkg.VerElem)
		}
		if name == "" {
			continue
		}
		if deps != nil {
			*deps = append(*deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   scope,
				Direct:  true,
			})
		}
		pkgPrefix := prefix
		if condition := strings.TrimSpace(pkg.Condition); condition != "" {
			pkgPrefix += "/" + url.PathEscape(condition)
		}
		appendNuGetDeclaration(declarations, locations, pkgPrefix, name, version, scope)
	}
}

func (p *centralPackagesParser) Parse(filename string, content []byte) (*core.Result, error) {
	var project csprojProject
	if err := xml.Unmarshal(content, &project); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	locations := make(map[string]int)
	for _, group := range project.ItemGroups {
		collectCentralPackageItems(group.PackageVersions, group.Condition, "package-versions", core.Runtime,
			nil, &declarations, locations)
		collectCentralPackageItems(group.GlobalPackageRefs, group.Condition, "global-package-references", core.Development,
			&deps, &declarations, locations)
	}
	return &core.Result{Dependencies: deps, Declarations: declarations}, nil
}

// parseReferenceInclude parses a Reference Include attribute.
// Format: "Name, Version=x.x.x.x, Culture=neutral, PublicKeyToken=..."
func parseReferenceInclude(include string) (string, string) {
	parts := strings.Split(include, ",")
	name := strings.TrimSpace(parts[0])
	version := ""

	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "Version=") {
			version = strings.TrimPrefix(part, "Version=")
			break
		}
	}

	return name, version
}

// isSystemAssembly checks if the assembly is a system/framework assembly.
func isSystemAssembly(name string) bool {
	systemPrefixes := []string{
		"System",
		"Microsoft.CSharp",
		"mscorlib",
		"WindowsBase",
		"PresentationCore",
		"PresentationFramework",
	}
	for _, prefix := range systemPrefixes {
		if name == prefix || strings.HasPrefix(name, prefix+".") {
			return true
		}
	}
	return false
}

// nuspecParser parses *.nuspec files.
type nuspecParser struct{}

type nuspecPackage struct {
	Metadata struct {
		ID          string        `xml:"id"`
		Version     string        `xml:"version"`
		License     nuspecLicense `xml:"license"`
		Summary     *string       `xml:"summary"`
		Description *string       `xml:"description"`
		Tags        *string       `xml:"tags"`
		ProjectURL  *string       `xml:"projectUrl"`
		Readme      *string       `xml:"readme"`
		LicenseURL  string        `xml:"licenseUrl"`
		IconURL     string        `xml:"iconUrl"`
		Repository  struct {
			URL string `xml:"url,attr"`
		} `xml:"repository"`
		Dependencies struct {
			Groups []nuspecDepGroup `xml:"group"`
			Deps   []nuspecDep      `xml:"dependency"`
		} `xml:"dependencies"`
	} `xml:"metadata"`
}

type nuspecLicense struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type nuspecDepGroup struct {
	TargetFramework string      `xml:"targetFramework,attr"`
	Deps            []nuspecDep `xml:"dependency"`
}

type nuspecDep struct {
	ID      string `xml:"id,attr"`
	Version string `xml:"version,attr"`
}

func (p *nuspecParser) Parse(filename string, content []byte) (*core.Result, error) {
	var pkg nuspecPackage
	if err := xml.Unmarshal(content, &pkg); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	seen := make(map[string]bool)
	locations := make(map[string]int)

	// Parse ungrouped dependencies
	for _, dep := range pkg.Metadata.Dependencies.Deps {
		if dep.ID == "" {
			continue
		}
		appendNuGetDeclaration(&declarations, locations, "dependencies", dep.ID, dep.Version, core.Runtime)
		if seen[dep.ID] {
			continue
		}
		seen[dep.ID] = true

		deps = append(deps, core.Dependency{
			Name:    dep.ID,
			Version: dep.Version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}

	// Parse grouped dependencies
	for _, group := range pkg.Metadata.Dependencies.Groups {
		prefix := "dependency-groups"
		if framework := strings.TrimSpace(group.TargetFramework); framework != "" {
			prefix += "/" + url.PathEscape(framework)
		}
		for _, dep := range group.Deps {
			if dep.ID == "" {
				continue
			}
			appendNuGetDeclaration(&declarations, locations, prefix, dep.ID, dep.Version, core.Runtime)
			if seen[dep.ID] {
				continue
			}
			seen[dep.ID] = true

			deps = append(deps, core.Dependency{
				Name:    dep.ID,
				Version: dep.Version,
				Scope:   core.Runtime,
				Direct:  true,
			})
		}
	}

	result := &core.Result{
		Name:         pkg.Metadata.ID,
		Version:      pkg.Metadata.Version,
		Dependencies: deps,
		Declarations: declarations,
	}
	result.Metadata = nuspecMetadata(&pkg)
	licenseValue := strings.TrimSpace(pkg.Metadata.License.Value)
	switch strings.ToLower(strings.TrimSpace(pkg.Metadata.License.Type)) {
	case "expression":
		if licenseValue != "" {
			result.Licenses = []string{licenseValue}
		}
	case "file":
		result.LicenseFile = licenseValue
	}
	return result, nil
}

// nuspecMetadata returns the descriptive nuspec fields. Summary and
// description stay verbatim, while tags are split on white space and URLs and
// the README path are trimmed.
func nuspecMetadata(pkg *nuspecPackage) core.Metadata {
	metadata := core.Metadata{
		Summary:     pkg.Metadata.Summary,
		Description: pkg.Metadata.Description,
		Homepage:    trimmedOptional(pkg.Metadata.ProjectURL),
		Readme:      trimmedOptional(pkg.Metadata.Readme),
	}
	if pkg.Metadata.Tags != nil {
		metadata.Keywords = append([]string{}, strings.Fields(*pkg.Metadata.Tags)...)
	}
	for _, link := range []core.Link{
		{Label: "repository", URL: pkg.Metadata.Repository.URL},
		{Label: "licenseUrl", URL: pkg.Metadata.LicenseURL},
		{Label: "iconUrl", URL: pkg.Metadata.IconURL},
	} {
		if link.URL = strings.TrimSpace(link.URL); link.URL != "" {
			metadata.Links = append(metadata.Links, link)
		}
	}
	return metadata
}

func trimmedOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

// packagesConfigParser parses packages.config files.
type packagesConfigParser struct{}

type packagesConfig struct {
	Packages []packagesConfigPkg `xml:"package"`
}

type packagesConfigPkg struct {
	ID                    string `xml:"id,attr"`
	Version               string `xml:"version,attr"`
	DevelopmentDependency string `xml:"developmentDependency,attr"`
}

func (p *packagesConfigParser) Parse(filename string, content []byte) (*core.Result, error) {
	var config packagesConfig
	if err := xml.Unmarshal(content, &config); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	locations := make(map[string]int)

	for _, pkg := range config.Packages {
		if pkg.ID == "" {
			continue
		}

		scope := core.Runtime
		if pkg.DevelopmentDependency == "true" {
			scope = core.Development
		}

		deps = append(deps, core.Dependency{
			Name:    pkg.ID,
			Version: pkg.Version,
			Scope:   scope,
			Direct:  true,
		})
		appendNuGetDeclaration(&declarations, locations, "packages", pkg.ID, pkg.Version, scope)
	}

	return &core.Result{Dependencies: deps, Declarations: declarations}, nil
}

// packagesLockParser parses packages.lock.json files.
type packagesLockParser struct{}

type packagesLockJSON struct {
	Version      int                                   `json:"version"`
	Dependencies map[string]map[string]packagesLockPkg `json:"dependencies"`
}

type packagesLockPkg struct {
	Type        string `json:"type"`
	Resolved    string `json:"resolved"`
	ContentHash string `json:"contentHash"`
}

func (p *packagesLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock packagesLockJSON
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	capacity := 0
	for _, framework := range lock.Dependencies {
		capacity = max(capacity, len(framework))
	}
	var deps []core.Dependency
	if capacity > 0 {
		deps = make([]core.Dependency, 0, capacity)
	}
	positions := make(map[string]int)

	for _, target := range slices.Sorted(maps.Keys(lock.Dependencies)) {
		framework := lock.Dependencies[target]
		for _, name := range slices.Sorted(maps.Keys(framework)) {
			pkg := framework[name]

			direct := pkg.Type == "Direct"

			deps = core.AppendPreferredDependency(deps, positions, core.Dependency{
				Name:        name,
				Version:     pkg.Resolved,
				Scope:       core.Runtime,
				Integrity:   nugetSHA512Integrity(pkg.ContentHash),
				Direct:      direct,
				DirectKnown: direct || pkg.Type == "Transitive" || pkg.Type == "CentralTransitive",
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// paketLockParser parses paket.lock files.
type paketLockParser struct{}

var (
	// Match indented package line: "    PackageName (version)"
	paketPkgRegex = regexp.MustCompile(`^\s{4}([A-Za-z][A-Za-z0-9._-]*)\s+\(([^)]+)\)`)
)

func (p *paketLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var deps []core.Dependency
	lines := strings.SplitSeq(string(content), "\n")
	seen := make(map[string]bool)
	inNuget := false

	for line := range lines {
		line = strings.TrimSuffix(line, "\r")
		// Check for NUGET section
		if line == "NUGET" {
			inNuget = true
			continue
		}

		// Check for other top-level sections
		if len(line) > 0 && line[0] != ' ' {
			if line != "NUGET" {
				inNuget = false
			}
			continue
		}

		if !inNuget {
			continue
		}

		// Parse package line
		if match := paketPkgRegex.FindStringSubmatch(line); match != nil {
			name := match[1]
			version := match[2]

			if seen[name] {
				continue
			}
			seen[name] = true

			deps = append(deps, core.Dependency{
				Name:    name,
				Version: version,
				Scope:   core.Runtime,
				Direct:  false,
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// projectAssetsParser parses project.assets.json files.
type projectAssetsParser struct{}

type projectAssetsJSON struct {
	Targets map[string]map[string]struct {
		Type string `json:"type"`
	} `json:"targets"`
	Libraries map[string]libraryEntry `json:"libraries"`
}

func (p *projectAssetsParser) Parse(filename string, content []byte) (*core.Result, error) {
	var assets projectAssetsJSON
	if err := json.Unmarshal(content, &assets); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	capacity := 0
	for _, framework := range assets.Targets {
		count := 0
		for key, pkg := range framework {
			if pkg.Type == "package" && strings.Contains(key, "/") {
				count++
			}
		}
		capacity = max(capacity, count)
	}
	var deps []core.Dependency
	if capacity > 0 {
		deps = make([]core.Dependency, 0, capacity)
	}
	seen := make(map[string]bool)

	for _, framework := range assets.Targets {
		for key, pkg := range framework {
			// Skip non-package entries (like "project" types)
			if pkg.Type != "package" {
				continue
			}

			// Key format: "name/version"
			const nameVersionParts = 2
			parts := strings.SplitN(key, "/", nameVersionParts)
			if len(parts) != nameVersionParts {
				continue
			}

			name := parts[0]
			version := parts[1]

			if seen[name] {
				continue
			}
			seen[name] = true

			deps = append(deps, core.Dependency{
				Name:      name,
				Version:   version,
				Scope:     core.Runtime,
				Integrity: nugetSHA512Integrity(assets.Libraries[key].SHA512),
				Direct:    false,
			})
		}
	}

	return &core.Result{Dependencies: deps}, nil
}

// projectJSONParser parses Project.json files (legacy DNX/ASP.NET 5 format).
type projectJSONParser struct{}

type projectJSON struct {
	Dependencies map[string]any `json:"dependencies"`
	Scripts      map[string]any `json:"scripts"`
}

func (p *projectJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var proj projectJSON
	if err := json.Unmarshal(content, &proj); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	locations := make(map[string]int)

	for name, value := range proj.Dependencies {
		version := ""
		switch v := value.(type) {
		case string:
			version = v
		case map[string]any:
			if ver, ok := v["version"].(string); ok {
				version = ver
			}
		}

		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
		appendNuGetDeclaration(&declarations, locations, "dependencies", name, version, core.Runtime)
	}

	return &core.Result{Dependencies: deps, Declarations: declarations, Scripts: core.StringScripts(proj.Scripts)}, nil
}

// libraryEntry holds the fields shared by deps.json and project.lock.json libraries.
type libraryEntry struct {
	Type   string `json:"type"`
	SHA512 string `json:"sha512"`
}

func nugetSHA512Integrity(hash string) string {
	hash = strings.TrimSpace(hash)
	if hash == "" || strings.HasPrefix(hash, "sha512-") {
		return hash
	}

	return "sha512-" + hash
}

// parseLibraries extracts dependencies from a "Name/Version" keyed library map,
// shared by depsJSONParser and projectLockJSONParser.
func parseLibraries(filename string, content []byte) ([]core.Dependency, error) {
	var raw struct {
		Libraries map[string]libraryEntry `json:"libraries"`
	}
	if err := json.Unmarshal(content, &raw); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	count := 0
	for key, lib := range raw.Libraries {
		if lib.Type != "project" && strings.Contains(key, "/") {
			count++
		}
	}
	var deps []core.Dependency
	if count > 0 {
		deps = make([]core.Dependency, 0, count)
	}

	for key, lib := range raw.Libraries {
		if lib.Type == "project" {
			continue
		}

		const nameVersionParts = 2
		parts := strings.SplitN(key, "/", nameVersionParts)
		if len(parts) != nameVersionParts {
			continue
		}

		deps = append(deps, core.Dependency{
			Name:      parts[0],
			Version:   parts[1],
			Scope:     core.Runtime,
			Integrity: nugetSHA512Integrity(lib.SHA512),
			Direct:    false,
		})
	}

	return deps, nil
}

// depsJSONParser parses *.deps.json files (.NET Core runtime deps).
type depsJSONParser struct{}

func (p *depsJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	deps, err := parseLibraries(filename, content)
	return &core.Result{Dependencies: deps}, err
}

// projectLockJSONParser parses Project.lock.json files (legacy DNX format).
type projectLockJSONParser struct{}

func (p *projectLockJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	deps, err := parseLibraries(filename, content)
	return &core.Result{Dependencies: deps}, err
}
