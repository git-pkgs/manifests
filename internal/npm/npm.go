package npm

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"iter"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"
)

func init() {
	// package.json - manifest
	core.Register("npm", core.Manifest, &npmPackageJSONParser{}, core.ExactMatch("package.json"))
	core.Register("npm", core.Config, &npmRCParser{}, core.ExactMatch(".npmrc"))

	// package-lock.json - lockfile
	core.Register("npm", core.Lockfile, &npmPackageLockParser{}, core.ExactMatch("package-lock.json", "npm-shrinkwrap.json"))

	// npm-ls.json - lockfile (output from npm ls --json)
	core.Register("npm", core.Lockfile, &npmLsParser{}, core.ExactMatch("npm-ls.json"))
}

type npmRCParser struct{}

func (p *npmRCParser) Parse(_ string, content []byte) (*core.Result, error) {
	var provenance *bool
	var registries []core.Registry
	registryIndex := make(map[string]int)
	for line := range bytes.Lines(content) {
		key, value, ok := strings.Cut(strings.TrimSpace(string(line)), "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if scope, isRegistry := npmRCRegistryScope(key); isRegistry {
			// npm keeps the last value for a repeated key.
			registry := core.Registry{URL: npmRCValue(value), Scope: scope, Replaces: true}
			if i, seen := registryIndex[scope]; seen {
				registries[i] = registry
			} else {
				registryIndex[scope] = len(registries)
				registries = append(registries, registry)
			}
			continue
		}
		if !strings.EqualFold(key, "provenance") {
			continue
		}
		switch strings.ToLower(npmRCValue(value)) {
		case "true":
			enabled := true
			provenance = &enabled
		case "false":
			enabled := false
			provenance = &enabled
		default:
			provenance = nil
		}
	}
	return &core.Result{Publication: core.Publication{Provenance: provenance}, Registries: registries}, nil
}

// npmRCRegistryScope reports whether key sets the default registry or a scoped
// one such as @acme:registry, returning the scope. Auth keys never match.
func npmRCRegistryScope(key string) (string, bool) {
	if strings.EqualFold(key, "registry") {
		return "", true
	}
	scope, setting, ok := strings.Cut(key, ":")
	if !ok || !strings.HasPrefix(scope, "@") || len(scope) == 1 || !strings.EqualFold(setting, "registry") {
		return "", false
	}
	return scope, true
}

func npmRCValue(value string) string {
	value = strings.TrimSpace(value)
	var quote byte
	escaped := false
	for index := 0; index < len(value); index++ {
		character := value[index]
		if escaped {
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if character == quote {
				quote = 0
			}
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			continue
		}
		if (character == '#' || character == ';') &&
			(index == 0 || value[index-1] == ' ' || value[index-1] == '\t') {
			value = value[:index]
			break
		}
	}
	value = strings.TrimSpace(value)
	if len(value) >= 2 &&
		((value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'')) {
		value = value[1 : len(value)-1]
	}
	return strings.TrimSpace(value)
}

// npmPackageJSONParser parses package.json files.
type npmPackageJSONParser struct{}

type packageJSON struct {
	Engines              any             `json:"engines"`
	PackageManager       any             `json:"packageManager"`
	Name                 string          `json:"name"`
	Version              string          `json:"version"`
	License              any             `json:"license"`
	Licenses             []npmLicense    `json:"licenses"`
	Scripts              map[string]any  `json:"scripts"`
	Dependencies         map[string]any  `json:"dependencies"`
	DevDependencies      map[string]any  `json:"devDependencies"`
	OptionalDependencies map[string]any  `json:"optionalDependencies"`
	PeerDependencies     map[string]any  `json:"peerDependencies"`
	PublishConfig        json.RawMessage `json:"publishConfig"`
	Overrides            json.RawMessage `json:"overrides"`
	Resolutions          json.RawMessage `json:"resolutions"`
	Pnpm                 json.RawMessage `json:"pnpm"`
	packageJSONMetadata
}

func (pkg packageJSON) requirements() []core.Requirement {
	var out []core.Requirement
	engines, _ := pkg.Engines.(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(engines)) {
		constraint, ok := engines[name].(string)
		if !ok {
			continue
		}
		kind := core.RequirementRuntime
		switch name {
		case "npm", "pnpm", "yarn":
			kind = core.RequirementPackageManager
		}
		out = append(out, core.Requirement{Kind: kind, Name: name, Constraint: constraint})
	}
	if spec, ok := pkg.PackageManager.(string); ok {
		name, version, _ := strings.Cut(spec, "@")
		if name != "" {
			out = append(out, core.Requirement{Kind: core.RequirementPackageManager, Name: name, Constraint: version})
		}
	}
	return out
}

type publishConfig struct {
	Provenance json.RawMessage `json:"provenance"`
}

type npmLicense struct {
	Type string `json:"type"`
}

func (p *npmPackageJSONParser) Parse(filename string, content []byte) (*core.Result, error) {
	var pkg packageJSON
	if err := json.Unmarshal(content, &pkg); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	var ranges map[string]npmDeclarationRange
	if len(pkg.Dependencies)+len(pkg.DevDependencies)+len(pkg.OptionalDependencies)+len(pkg.PeerDependencies) > 0 {
		ranges = npmDeclarationRanges(content)
	}
	collectNpmDeclarations(&deps, &declarations, ranges, "dependencies", pkg.Dependencies, core.Runtime)
	collectNpmDeclarations(&deps, &declarations, ranges, "devDependencies", pkg.DevDependencies, core.Development)
	collectNpmDeclarations(&deps, &declarations, ranges, "optionalDependencies", pkg.OptionalDependencies, core.Optional)
	collectNpmDeclarations(&deps, &declarations, ranges, "peerDependencies", pkg.PeerDependencies, core.Runtime)

	return &core.Result{
		Name:         pkg.Name,
		Version:      pkg.Version,
		Requirements: pkg.requirements(),
		Licenses:     npmLicenses(pkg.License, pkg.Licenses),
		Scripts:      core.StringScripts(pkg.Scripts),
		Dependencies: deps,
		Declarations: declarations,
		Replacements: packageJSONReplacements(pkg.Overrides, pkg.Resolutions, pkg.Pnpm),
		Publication: core.Publication{
			Provenance: npmPublishConfigProvenance(pkg.PublishConfig),
		},
		Metadata: pkg.metadata(),
	}, nil
}

func npmPublishConfigProvenance(raw json.RawMessage) *bool {
	var config publishConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil
	}
	var provenance *bool
	if err := json.Unmarshal(config.Provenance, &provenance); err != nil {
		return nil
	}
	return provenance
}

// collectNpmDeclarations appends dependencies and source declarations from
// one package.json dependency block.
func collectNpmDeclarations(
	dependencies *[]core.Dependency,
	declarations *[]core.Declaration,
	ranges map[string]npmDeclarationRange,
	location string,
	values map[string]any,
	scope core.Scope,
) {
	for name, value := range values {
		if isNpmComment(name) {
			continue
		}
		version, ok := value.(string)
		if !ok {
			continue
		}
		realName, realVersion := parseNpmAlias(name, version)
		ecosystem := ""
		if jsrName, jsrVersion, ok := parseJSRDependency(name, version); ok {
			realName, realVersion, ecosystem = jsrName, jsrVersion, "deno"
		}
		source := npmDependencySource(version)
		noPURL := source.Kind != ""
		*dependencies = append(*dependencies, core.Dependency{
			Name:      realName,
			Version:   realVersion,
			Scope:     scope,
			Direct:    true,
			NoPURL:    noPURL,
			Source:    source,
			Ecosystem: ecosystem,
		})
		declarationLocation := location + "/" + url.PathEscape(name)
		span := ranges[declarationLocation]
		*declarations = append(*declarations, core.Declaration{
			Name:         realName,
			Version:      realVersion,
			Scope:        scope,
			Direct:       true,
			NoPURL:       noPURL,
			Location:     declarationLocation,
			Source:       source,
			Ecosystem:    ecosystem,
			NameRange:    span.name,
			VersionRange: span.version,
		})
	}
}

// parseJSRDependency reads a "jsr:<range>" or "jsr:@scope/name@<range>" spec,
// which pnpm installs from JSR. The package gets the identity deno.json gives it.
func parseJSRDependency(name, spec string) (string, string, bool) {
	rest, ok := strings.CutPrefix(spec, "jsr:")
	if !ok {
		return "", "", false
	}
	if strings.HasPrefix(rest, "@") {
		jsrName, jsrVersion := parseJSRSpec(rest)
		return jsrName, jsrVersion, true
	}
	return name, rest, true
}

// npmDependencySource classifies a dependency spec whose source is outside the npm registry.
func npmDependencySource(spec string) core.Source {
	if strings.HasPrefix(spec, "workspace:") {
		return core.Source{Kind: core.SourcePath, Value: spec}
	}
	return npmReplacementSpec(spec).Source
}

func npmLicenses(license any, legacy []npmLicense) []string {
	var licenses []string
	switch value := license.(type) {
	case string:
		if value != "" {
			licenses = append(licenses, value)
		}
	case map[string]any:
		if valueType, ok := value["type"].(string); ok && valueType != "" {
			licenses = append(licenses, valueType)
		}
	}
	for _, value := range legacy {
		if value.Type != "" {
			licenses = append(licenses, value.Type)
		}
	}
	return licenses
}

// isNpmComment checks if a dependency name is actually a comment.
// npm allows keys starting with "//" as comments in package.json.
func isNpmComment(name string) bool {
	return strings.HasPrefix(name, "//")
}

// parseNpmAlias handles npm alias syntax: "alias-name": "npm:@scope/real-name@version"
func parseNpmAlias(name, version string) (string, string) {
	if strings.HasPrefix(version, "npm:") {
		// Format: npm:@scope/package@version or npm:package@version
		aliased := strings.TrimPrefix(version, "npm:")
		if idx := strings.LastIndex(aliased, "@"); idx > 0 {
			return aliased[:idx], aliased[idx+1:]
		}
		return aliased, ""
	}
	return name, version
}

// npmPackageLockParser parses package-lock.json files.
type npmPackageLockParser struct{}

// packageLockJSON supports both v1/v2 and v3 lockfile formats.
type packageLockJSON struct {
	LockfileVersion int `json:"lockfileVersion"`
	// v1/v2 format
	Dependencies map[string]packageLockDep `json:"dependencies"`
}

type packageLockDep struct {
	Version      string                    `json:"version"`
	Resolved     string                    `json:"resolved"`
	Integrity    string                    `json:"integrity"`
	Dev          bool                      `json:"dev"`
	Optional     bool                      `json:"optional"`
	Dependencies map[string]packageLockDep `json:"dependencies"`
}

type packageLockRoot struct {
	Dependencies         map[string]json.RawMessage `json:"dependencies"`
	DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
	OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
	PeerDependencies     map[string]json.RawMessage `json:"peerDependencies"`
}

const packageLockPackagesField = "packages"

var packageLockPackagesKey = []byte(`"` + packageLockPackagesField + `"`)

var errPackageLock = errors.New("malformed JSON")

func (p *npmPackageLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	// Without a packages section the lockfile is v1: nested dependencies only.
	if !bytes.Contains(content, packageLockPackagesKey) || !hasPackageLockPackages(content) {
		var lock packageLockJSON
		if err := json.Unmarshal(content, &lock); err != nil {
			return nil, &core.ParseError{Filename: filename, Err: err}
		}
		return &core.Result{Dependencies: parsePackageLockV1(lock.Dependencies)}, nil
	}

	// npm writes one key per line, which the line scanner reads without
	// decoding the document, so a string with an escape or an object written
	// on one line goes to the decoder.
	if bytes.IndexByte(content, '\\') < 0 && !bytes.Contains(content, []byte(`{"`)) && !bytes.Contains(content, []byte(`{ "`)) {
		if deps := parsePackageLockV3Lines(content); len(deps) > 0 {
			return &core.Result{Dependencies: deps}, nil
		}
	}

	// Any other formatting, compact JSON included.
	deps, err := decodePackageLock(content)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	return &core.Result{Dependencies: deps}, nil
}

func hasPackageLockPackages(content []byte) bool {
	decoder := newPackageLockDecoder(content)
	if !decodeJSONObjectOpening(decoder) {
		return false
	}
	for decoder.PeekKind() != '}' {
		key, ok := decodeJSONKey(decoder)
		if !ok {
			return false
		}
		if key == packageLockPackagesField {
			return true
		}
		if !skipJSONValue(decoder) {
			return false
		}
	}
	return false
}

func parsePackageLockV1(deps map[string]packageLockDep) []core.Dependency {
	count := countPackageLockV1(deps)
	if count == 0 {
		return nil
	}
	return appendPackageLockV1(make([]core.Dependency, 0, count), deps)
}

func countPackageLockV1(deps map[string]packageLockDep) int {
	count := len(deps)
	for _, dep := range deps {
		count += countPackageLockV1(dep.Dependencies)
	}
	return count
}

// appendPackageLockV1 goes by name, because a version installed twice can have
// another hash or source in each place, and callers may keep the first.
func appendPackageLockV1(result []core.Dependency, deps map[string]packageLockDep) []core.Dependency {
	for _, installName := range slices.Sorted(maps.Keys(deps)) {
		dep := deps[installName]
		// A v1 alias keeps the real package in its version: "npm:lodash@4.17.21".
		name, version := parseNpmAlias(installName, dep.Version)
		scope := core.Runtime
		if dep.Dev {
			scope = core.Development
		} else if dep.Optional {
			scope = core.Optional
		}

		dependency := core.Dependency{
			Name:      name,
			Version:   version,
			Scope:     scope,
			Integrity: dep.Integrity,
			Direct:    false,
		}
		// For Git and tarball URL dependencies v1 stores the location in
		// version and no package version.
		if source, ok := npmLockGitSource(version); ok {
			dependency.Version, dependency.Source = "", source
			dependency.PURL = npmGitPURL(dependency)
		} else if npmDependencySource(version).Kind == core.SourceURL {
			tarball := core.WithoutCredentials(version)
			dependency.Version, dependency.Source = "", core.Source{Kind: core.SourceURL, Value: tarball}
			dependency.PURL = npmQualifiedPURL(dependency, "download_url", tarball)
		} else {
			setNpmLockSource(&dependency, dep.Resolved)
		}
		result = append(result, dependency)

		if len(dep.Dependencies) > 0 {
			result = appendPackageLockV1(result, dep.Dependencies)
		}
	}
	return result
}

// packageLockEntry is one entry of the v2/v3 "packages" object, filled either
// by the line scanner or by the JSON decoder. Path holds the install path the
// entry is keyed by.
type packageLockEntry struct {
	Path string `json:"-"`
	// Name is the real package name, recorded when it differs from the path.
	Name        string `json:"name"`
	Version     string `json:"version"`
	Integrity   string `json:"integrity"`
	Resolved    string `json:"resolved"`
	Dev         bool   `json:"dev"`
	Optional    bool   `json:"optional"`
	DevOptional bool   `json:"devOptional"`
	Link        bool   `json:"link"`
}

func (e *packageLockEntry) reset(path string) {
	*e = packageLockEntry{Path: path}
}

// hasContent reports whether the entry describes a package. A Git entry is
// identified by its commit, so it may have no version.
func (e *packageLockEntry) hasContent() bool {
	if e.Path == "" {
		return false
	}
	if e.Version != "" || e.Link {
		return true
	}
	_, git := npmLockGitSource(e.Resolved)
	return git
}

func (e *packageLockEntry) toDependency(directDependencies map[string]bool) (core.Dependency, bool) {
	// Workspace folders such as packages/foo are covered by their node_modules link.
	if !strings.HasPrefix(e.Path, "node_modules/") && !strings.Contains(e.Path, "/node_modules/") {
		return core.Dependency{}, false
	}
	installName := extractPackageName(e.Path)
	if installName == "" || !e.hasContent() {
		return core.Dependency{}, false
	}
	name := installName
	if e.Name != "" {
		name = e.Name
	}
	scope := core.Runtime
	if e.Dev || e.DevOptional {
		scope = core.Development
	} else if e.Optional {
		scope = core.Optional
	}
	topLevel := !strings.Contains(strings.TrimPrefix(e.Path, "node_modules/"), "node_modules/")
	// Root dependencies are keyed by install name, so an alias is matched by it.
	direct := topLevel && directDependencies[installName]
	dependency := core.Dependency{
		Name:        name,
		Version:     e.Version,
		Scope:       scope,
		Integrity:   e.Integrity,
		Direct:      direct,
		DirectKnown: directDependencies != nil,
	}
	if e.Link {
		// A link resolves to a local package path, not a package registry.
		dependency.Source = core.Source{Kind: core.SourcePath, Value: e.Resolved}
	} else {
		setNpmLockSource(&dependency, e.Resolved)
	}
	return dependency, true
}

// npmLockGitSource reads a resolved Git locator, written as repository#commit.
func npmLockGitSource(locator string) (core.Source, bool) {
	repo, commit, _ := strings.Cut(locator, "#")
	if commit == "" {
		return core.Source{}, false
	}
	source := npmDependencySource(repo)
	switch source.Kind {
	case core.SourceGit, core.SourceGitHub:
		source.Value = core.WithoutCredentials(source.Value)
		source.Ref = commit
		return source, true
	}
	return core.Source{}, false
}

// npmLockGitRepo returns a lockfile's Git repository URL in the form package-lock.json writes.
func npmLockGitRepo(location string) (string, bool) {
	// scp-style user@host:path, as pnpm writes repo.
	if user, rest, ok := strings.Cut(location, "@"); ok && user != "" && !strings.Contains(user, "/") && !strings.Contains(location, "://") {
		if host, path, ok := strings.Cut(rest, ":"); ok && host != "" && path != "" && !strings.Contains(host, "/") {
			return "git+ssh://" + user + "@" + host + "/" + strings.TrimPrefix(path, "/"), true
		}
	}
	switch {
	case strings.HasPrefix(location, "git+"), strings.HasPrefix(location, "git://"):
		return location, true
	case strings.HasPrefix(location, "ssh://"):
		return "git+" + location, true
	// An http(s) URL ending in .git is a repository, not a download.
	case (strings.HasPrefix(location, "https://") || strings.HasPrefix(location, "http://")) &&
		strings.HasSuffix(location, ".git"):
		return "git+" + location, true
	}
	return "", false
}

// npmLockCommitRepo reads a repository the lockfile already marks as Git with a
// commit, where an http(s) URL needs no .git suffix, as for https://git.example.com/group/proj.
func npmLockCommitRepo(location string) (string, bool) {
	if repo, ok := npmLockGitRepo(location); ok {
		return repo, true
	}
	if strings.HasPrefix(location, "https://") || strings.HasPrefix(location, "http://") {
		return "git+" + location, true
	}
	return "", false
}

// setNpmLockSource records where a lockfile entry was resolved from: a Git
// repository or a tarball URL as its Source, a registry as its RegistryURL.
func setNpmLockSource(dep *core.Dependency, resolved string) {
	source, ok := npmLockGitSource(resolved)
	if ok {
		dep.Source = source
		dep.PURL = npmGitPURL(*dep)
		return
	}
	dep.RegistryURL = core.WithoutCredentials(resolved)
	registry, ok := npmTarballRegistry(dep.Name, dep.Version, dep.RegistryURL)
	switch {
	case ok && purl.IsNonDefaultRegistry("npm", registry):
		// The purl names the registry, which the tarball URL only contains.
		dep.PURL = purl.BuildPURLString("npm", dep.Name, dep.Version, registry)
	case !ok && npmDependencySource(dep.RegistryURL).Kind == core.SourceURL && purl.IsNonDefaultRegistry("npm", dep.RegistryURL):
		dep.Source = core.Source{Kind: core.SourceURL, Value: dep.RegistryURL}
		dep.PURL = npmQualifiedPURL(*dep, "download_url", dep.RegistryURL)
		dep.RegistryURL = ""
	}
}

// npmTarballRegistry returns the registry a tarball was downloaded from, for
// URLs in the <registry>/<name>/-/<file> layout npm registries serve and the
// layouts of GitHub Packages and JSR.
func npmTarballRegistry(name, version, tarball string) (string, bool) {
	if i := strings.IndexAny(tarball, "?#"); i >= 0 {
		tarball = tarball[:i]
	}
	names := []string{name, strings.Replace(name, "/", "%2f", 1), strings.Replace(name, "/", "%2F", 1)}
	// GitLab serves every project route under <project>/-/, so the file has
	// to be the package's tarball name, which carries at most a scope.
	if prefix, file, ok := strings.Cut(tarball, "/-/"); ok && isNpmTarballFile(name, file) {
		for _, escaped := range names {
			if registry, ok := strings.CutSuffix(prefix, "/"+escaped); ok {
				return registry, true
			}
		}
	}
	// GitHub Packages keeps the case the package was published under.
	lower := strings.ToLower(tarball)
	for _, escaped := range names {
		layout := strings.ToLower("/download/" + escaped + "/" + version + "/")
		if i := strings.Index(lower, layout); i >= 0 && isHex(lower[i+len(layout):]) {
			return tarball[:i], true
		}
	}
	// JSR serves <registry>/~/<n>/<name>/<version>.tgz.
	for _, escaped := range names {
		prefix, ok := strings.CutSuffix(tarball, "/"+escaped+"/"+version+".tgz")
		if i := strings.LastIndex(prefix, "/~/"); ok && i >= 0 && !strings.Contains(prefix[i+len("/~/"):], "/") {
			return prefix[:i], true
		}
	}
	return "", false
}

func isNpmTarballFile(name, file string) bool {
	if strings.Count(file, "/") > 1 {
		return false
	}
	base := file[strings.LastIndexByte(file, '/')+1:]
	unscoped := name[strings.LastIndexByte(name, '/')+1:]
	return strings.HasSuffix(base, ".tgz") && strings.HasPrefix(base, unscoped+"-")
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return s != ""
}

// npmGitHosts maps npm's hosted Git shorthands to the URL they stand for.
var npmGitHosts = map[string]string{
	"gitlab":    "git+https://gitlab.com/",
	"bitbucket": "git+https://bitbucket.org/",
	"gist":      "git+https://gist.github.com/",
}

// npmGitPURL builds the purl of a package installed from Git. The repository
// and commit go in vcs_url, since the name and version alone would identify
// the registry package.
func npmGitPURL(dep core.Dependency) string {
	repo := dep.Source.Value
	if dep.Source.Kind == core.SourceGitHub {
		repo = "git+https://github.com/" + strings.TrimSuffix(repo, ".git") + ".git"
	} else if host, path, ok := strings.Cut(repo, ":"); ok && npmGitHosts[host] != "" {
		repo = npmGitHosts[host] + strings.TrimSuffix(path, ".git") + ".git"
	}
	return npmQualifiedPURL(dep, "vcs_url", repo+"@"+dep.Source.Ref)
}

// npmQualifiedPURL builds the purl of a dependency with one more qualifier.
func npmQualifiedPURL(dep core.Dependency, key, value string) string {
	parsed, err := purl.Parse(purl.BuildPURLString("npm", dep.Name, dep.Version, ""))
	if err != nil {
		return ""
	}
	return parsed.WithQualifier(key, value).String()
}

func parsePackageLockDirectDependencies(content []byte) map[string]bool {
	decoder := newPackageLockDecoder(content)
	if !decodeJSONObjectOpening(decoder) {
		return nil
	}

	for decoder.PeekKind() != '}' {
		key, ok := decodeJSONKey(decoder)
		if !ok {
			return nil
		}
		if key == packageLockPackagesField {
			return decodePackageLockRootDependencies(decoder)
		}
		if !skipJSONValue(decoder) {
			return nil
		}
	}

	return nil
}

func decodePackageLockRootDependencies(decoder *jsontext.Decoder) map[string]bool {
	if !decodeJSONObjectOpening(decoder) {
		return nil
	}

	for decoder.PeekKind() != '}' {
		path, ok := decodeJSONKey(decoder)
		if !ok {
			return nil
		}
		if path == "" {
			declared, err := decodePackageLockRoot(decoder)
			if err != nil {
				return nil
			}
			return declared
		}
		if !skipJSONValue(decoder) {
			return nil
		}
	}

	return nil
}

func decodePackageLockRoot(decoder *jsontext.Decoder) (map[string]bool, error) {
	var root packageLockRoot
	if err := jsonv2.UnmarshalDecode(decoder, &root, json.DefaultOptionsV1()); err != nil {
		return nil, err
	}

	directDependencies := make(map[string]bool)
	collectPackageLockDependencyNames(directDependencies, root.Dependencies)
	collectPackageLockDependencyNames(directDependencies, root.DevDependencies)
	collectPackageLockDependencyNames(directDependencies, root.OptionalDependencies)
	collectPackageLockDependencyNames(directDependencies, root.PeerDependencies)
	return directDependencies, nil
}

func newPackageLockDecoder(content []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewReader(content), json.DefaultOptionsV1())
}

func decodeJSONObjectOpening(decoder *jsontext.Decoder) bool {
	opening, err := decoder.ReadToken()
	return err == nil && opening.Kind() == '{'
}

func decodeJSONKey(decoder *jsontext.Decoder) (string, bool) {
	token, err := decoder.ReadToken()
	if err != nil {
		return "", false
	}
	return token.String(), token.Kind() == '"'
}

func collectPackageLockDependencyNames(directDependencies map[string]bool, dependencies map[string]json.RawMessage) {
	for name := range dependencies {
		directDependencies[name] = true
	}
}

// updateFromLine reads a trimmed line and updates the entry's fields.
// Returns true if the line was consumed.
func (e *packageLockEntry) updateFromLine(trimmed string) bool {
	switch {
	case strings.HasPrefix(trimmed, `"name"`):
		if v := extractJSONStringValue(trimmed); v != "" {
			e.Name = v
		}
	case strings.HasPrefix(trimmed, `"version"`):
		if v := extractJSONStringValue(trimmed); v != "" {
			e.Version = v
		}
	case strings.HasPrefix(trimmed, `"integrity"`):
		if v := extractJSONStringValue(trimmed); v != "" {
			e.Integrity = v
		}
	case strings.HasPrefix(trimmed, `"resolved"`):
		if v := extractJSONStringValue(trimmed); v != "" {
			e.Resolved = v
		}
	case strings.HasPrefix(trimmed, `"dev": true`):
		e.Dev = true
	case strings.HasPrefix(trimmed, `"optional": true`):
		e.Optional = true
	case strings.HasPrefix(trimmed, `"devOptional": true`):
		e.DevOptional = true
	case strings.HasPrefix(trimmed, `"link": true`):
		e.Link = true
	default:
		return false
	}
	return true
}

// extractQuotedPath pulls the quoted string from a line like `"node_modules/foo": {`.
func extractQuotedPath(trimmed string) string {
	start := strings.IndexByte(trimmed, '"')
	if start < 0 {
		return ""
	}
	end := strings.IndexByte(trimmed[start+1:], '"')
	if end <= 0 {
		return ""
	}
	return trimmed[start+1 : start+1+end]
}

// isPackagePathLine returns true for lines like `"node_modules/name": {`.
func isPackagePathLine(trimmed string) bool {
	return strings.HasSuffix(trimmed, ": {") || strings.HasSuffix(trimmed, ":{")
}

// isPackagesSectionEnd detects the closing brace of the "packages" object.
func isPackagesSectionEnd(line, trimmed string) bool {
	line = strings.TrimSuffix(line, "\r")
	return (line == "  }," || line == "  }") && strings.HasPrefix(trimmed, "}")
}

// parsePackageLockV3Lines parses v3 format using line-based parsing.
// Format: "packages": { "node_modules/name": { "version": "x", ... } }
func parsePackageLockV3Lines(content []byte) []core.Dependency {
	text := string(content)
	count := 0
	for range packageLockV3Entries(text) {
		count++
	}
	var deps []core.Dependency
	if count > 0 {
		deps = make([]core.Dependency, 0, count)
	}
	directDependencies := parsePackageLockDirectDependencies(content)
	for entry := range packageLockV3Entries(text) {
		if dep, ok := entry.toDependency(directDependencies); ok {
			deps = append(deps, dep)
		}
	}
	if len(deps) == 0 {
		return nil
	}
	return deps
}

func packageLockV3Entries(content string) iter.Seq[packageLockEntry] {
	return func(yield func(packageLockEntry) bool) {
		inPackages := false
		var entry packageLockEntry

		for line := range strings.SplitSeq(content, "\n") {
			trimmed := strings.TrimSpace(line)

			if !inPackages {
				if strings.HasPrefix(trimmed, `"packages"`) {
					inPackages = true
				}
				continue
			}

			if isPackagesSectionEnd(line, trimmed) {
				break
			}

			if isPackagePathLine(trimmed) {
				if entry.hasContent() && !yield(entry) {
					return
				}
				entry.reset(extractQuotedPath(trimmed))
				continue
			}

			entry.updateFromLine(trimmed)
		}

		if entry.hasContent() {
			yield(entry)
		}
	}
}

// extractJSONStringValue extracts the string value from a JSON line like: "key": "value"
func extractJSONStringValue(line string) string {
	// Find the colon
	colonIdx := strings.IndexByte(line, ':')
	if colonIdx < 0 {
		return ""
	}
	rest := line[colonIdx+1:]
	// Find the opening quote
	start := strings.IndexByte(rest, '"')
	if start < 0 {
		return ""
	}
	// Find the closing quote
	end := strings.IndexByte(rest[start+1:], '"')
	if end < 0 {
		return ""
	}
	return rest[start+1 : start+1+end]
}

// decodePackageLock decodes the document, for lockfiles the line scanner cannot
// read. v2 and v3 list every installed package under "packages"; v1 only has
// the nested "dependencies" tree.
func decodePackageLock(content []byte) ([]core.Dependency, error) {
	decoder := newPackageLockDecoder(content)
	if !decodeJSONObjectOpening(decoder) {
		return nil, errPackageLock
	}

	var tree map[string]packageLockDep
	for decoder.PeekKind() != '}' {
		key, ok := decodeJSONKey(decoder)
		if !ok {
			return nil, errPackageLock
		}
		switch key {
		case packageLockPackagesField:
			if !decodeJSONObjectOpening(decoder) {
				return nil, errPackageLock
			}
			return decodePackageLockEntries(decoder)
		case "dependencies":
			if err := jsonv2.UnmarshalDecode(decoder, &tree, json.DefaultOptionsV1()); err != nil {
				return nil, err
			}
		default:
			if !skipJSONValue(decoder) {
				return nil, errPackageLock
			}
		}
	}

	return parsePackageLockV1(tree), nil
}

// decodePackageLockEntries reads the entries of an open "packages" object in
// document order. The root entry is converted last because it can appear after
// the packages it declares.
func decodePackageLockEntries(decoder *jsontext.Decoder) ([]core.Dependency, error) {
	var entries []packageLockEntry
	var directDependencies map[string]bool

	for decoder.PeekKind() != '}' {
		path, ok := decodeJSONKey(decoder)
		if !ok {
			return nil, errPackageLock
		}
		if path == "" {
			declared, err := decodePackageLockRoot(decoder)
			if err != nil {
				return nil, err
			}
			directDependencies = declared
			continue
		}
		entries = append(entries, packageLockEntry{Path: path})
		if err := jsonv2.UnmarshalDecode(decoder, &entries[len(entries)-1], json.DefaultOptionsV1()); err != nil {
			return nil, err
		}
	}

	deps := make([]core.Dependency, 0, len(entries))
	for i := range entries {
		if dep, ok := entries[i].toDependency(directDependencies); ok {
			deps = append(deps, dep)
		}
	}
	if len(deps) == 0 {
		return nil, nil
	}
	return deps, nil
}

// skipJSONValue reads past the next value without copying it.
func skipJSONValue(decoder *jsontext.Decoder) bool {
	return decoder.SkipValue() == nil
}

// extractPackageName extracts the package name from a node_modules path.
func extractPackageName(path string) string {
	// Remove leading node_modules/
	path = strings.TrimPrefix(path, "node_modules/")

	// For nested deps, get the last package in the chain
	if idx := strings.LastIndex(path, "node_modules/"); idx >= 0 {
		path = path[idx+len("node_modules/"):]
	}

	// Handle scoped packages (@scope/name)
	const scopeAndName = 2
	if strings.HasPrefix(path, "@") {
		// @scope/name - return the full scoped name
		const scopedParts = 3 // @scope/name/rest
		parts := strings.SplitN(path, "/", scopedParts)
		if len(parts) >= scopeAndName {
			return parts[0] + "/" + parts[1]
		}
	}

	// Regular package - just return the first path component
	if idx := strings.Index(path, "/"); idx >= 0 {
		return path[:idx]
	}
	return path
}

// npmLsParser parses npm-ls.json files (output from npm ls --json).
type npmLsParser struct{}

type npmLsJSON struct {
	Dependencies map[string]npmLsDep `json:"dependencies"`
}

type npmLsDep struct {
	Version      string              `json:"version"`
	Resolved     string              `json:"resolved"`
	Integrity    string              `json:"integrity"`
	Dev          bool                `json:"dev"`
	Dependencies map[string]npmLsDep `json:"dependencies"`
}

func (p *npmLsParser) Parse(filename string, content []byte) (*core.Result, error) {
	var ls npmLsJSON
	if err := json.Unmarshal(content, &ls); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	return &core.Result{Dependencies: parseNpmLsDeps(ls.Dependencies, make(map[string]bool))}, nil
}

// parseNpmLsDeps walks the tree in sorted order and reports each installed version once, so
// a package nested at two versions gives both, as the package-lock.json parsers do.
func parseNpmLsDeps(deps map[string]npmLsDep, seen map[string]bool) []core.Dependency {
	var result []core.Dependency

	for _, name := range slices.Sorted(maps.Keys(deps)) {
		dep := deps[name]
		if key := name + "@" + dep.Version; !seen[key] {
			seen[key] = true
			scope := core.Runtime
			if dep.Dev {
				scope = core.Development
			}
			dependency := core.Dependency{
				Name:      name,
				Version:   dep.Version,
				Scope:     scope,
				Integrity: dep.Integrity,
				Direct:    false,
			}
			setNpmLockSource(&dependency, dep.Resolved)
			result = append(result, dependency)
		}
		// A version repeated deeper can still have children found nowhere else.
		result = append(result, parseNpmLsDeps(dep.Dependencies, seen)...)
	}

	return result
}
