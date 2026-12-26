// Package core provides shared types and the parser registry.
package core

// Kind distinguishes manifest, lockfile, supplement, vendor and config records.
type Kind string

const (
	Manifest   Kind = "manifest"
	Lockfile   Kind = "lockfile"
	Supplement Kind = "supplement"
	Vendor     Kind = "vendor"
	// Config is package manager configuration, such as registry settings,
	// that declares no dependencies.
	Config Kind = "config"
)

// Scope indicates when a dependency is required.
type Scope string

const (
	Runtime     Scope = "runtime"
	Development Scope = "development"
	Test        Scope = "test"
	Build       Scope = "build"
	Optional    Scope = "optional"
)

// SourceKind identifies the kind of location named by a source declaration.
// The value describes syntax in the manifest, not a resolved package source.
type SourceKind string

const (
	SourceRegistry SourceKind = "registry"
	SourceGit      SourceKind = "git"
	SourcePath     SourceKind = "path"
	SourceGitHub   SourceKind = "github"
	SourceURL      SourceKind = "url"
)

// Source preserves an explicit source declaration without claiming that a
// dependency was resolved from it. Value is the literal URL, path, or
// ecosystem-specific coordinate.
type Source struct {
	Kind   SourceKind
	Value  string
	Branch string
	Tag    string
	Ref    string
	Rel    string
}

// Publication preserves package publication settings declared by a manifest.
type Publication struct {
	// Provenance reports an explicit request to publish provenance. Nil means
	// the manifest does not declare the setting.
	Provenance *bool
}

// Metadata holds descriptive package fields as written in the manifest. A nil
// pointer or slice means the field is absent; a pointer to "" or an empty
// Keywords slice means it is declared empty. Links is nil when no URL is
// declared.
type Metadata struct {
	// Summary is a short one-line description, when the format keeps it
	// separate from Description.
	Summary     *string
	Description *string
	// DescriptionContentType is the declared media type of Description,
	// such as "text/markdown".
	DescriptionContentType *string
	Keywords               []string
	Homepage               *string
	// Links holds other declared URLs, labelled with the format's own term.
	Links []Link
	// Readme is a declared README path. It is a reference and is not read.
	Readme *string
}

// Link is a declared URL with the label the manifest gives it.
type Link struct {
	Label string
	URL   string
}

// DependencyRequest records a constraint explicitly resolved to a lockfile entry.
type DependencyRequest struct {
	// Name is the requested name, which may be an alias.
	Name string
	// Constraint is the original version specifier.
	Constraint string
	// Importer is the project path as written in the lockfile.
	Importer string
	// Scope is the importer's dependency group.
	Scope Scope
	// Location identifies the request within the lockfile.
	Location string
}

// Dependency represents a parsed dependency from a manifest or lockfile.
type Dependency struct {
	Name    string
	Version string
	Scope   Scope
	// Integrity is an opaque verification value derived from the manifest or
	// lockfile. Its digest encoding is ecosystem-specific.
	Integrity string
	// Artifacts holds verification values for individual files of this
	// package version, such as a package archive and its manifest, when the
	// source records them separately. It is optional and independent of
	// Integrity. Parse orders the records and drops exact duplicates.
	Artifacts []ArtifactIntegrity `json:",omitempty"`
	// Requests lists explicit constraints selecting this record in source order.
	Requests []DependencyRequest `json:",omitempty"`
	Direct   bool
	// DirectKnown reports whether the source establishes directness. When
	// false, Direct retains its legacy value and may be a parser default.
	DirectKnown bool `json:",omitempty"`
	// PURL identifies the package. Parse preserves a parser-supplied value and
	// otherwise builds it from Ecosystem, Name and, for lockfiles and
	// supplements, Version.
	PURL string
	// Ecosystem is the dependency's ecosystem name, in the same form as
	// ParseResult.Ecosystem. A parser sets it when the package belongs to a
	// different ecosystem than the file, such as an npm package imported from
	// deno.json. Parse fills in the file's ecosystem otherwise and leaves it
	// empty when NoPURL is set.
	Ecosystem string
	// NoPURL marks a source-only entry, such as a direct download URL, whose
	// package identity is unknown. Parse leaves its PURL empty.
	NoPURL      bool
	RegistryURL string
	// Source is set only when this dependency has an explicit source override.
	// It is intentionally separate from RegistryURL because paths and Git
	// repositories are not package registries.
	Source Source
	// Extras lists the optional features requested with the dependency as
	// written, such as "socks" in requests[socks].
	Extras []string `json:",omitempty"`
	// Marker is the environment marker that conditions the dependency as
	// written, such as "python_version < '3.12'". It is not evaluated.
	Marker string `json:",omitempty"`
}

// ArtifactIntegrity is a verification value for one file of a dependency's
// package version.
type ArtifactIntegrity struct {
	// Artifact names the file the value verifies, using the source format's
	// own term, such as "toml" or "fpkg" in a Flix packages.lock.
	Artifact string
	// Algorithm is the hash algorithm as named by the source, such as
	// "sha256". It is empty when the source does not name one.
	Algorithm string
	// Digest is the hash value in the source's encoding, without the
	// algorithm name.
	Digest string
}

// Registry records configuration that directs a package manager to a package
// registry. URL never carries credentials.
type Registry struct {
	URL string
	// Scope limits the entry to a package scope or source, such as an npm
	// scope or the Cargo source being replaced. Empty applies to every package.
	Scope string
	// Replaces reports whether the registry is used instead of the default for
	// its scope rather than searched in addition to it.
	Replaces bool
	// File is the filename passed to Parse.
	File string
}

// Replacement records a directive that substitutes the package or source used
// for another package, without applying it. Location is ecosystem-specific and
// should be treated as an opaque identity.
type Replacement struct {
	Name               string
	Version            string
	ReplacementName    string
	ReplacementVersion string
	Source             Source
	// Patch is a patch file applied to the package, as written.
	Patch    string
	Location string
}

// Declaration is a dependency-like reference at a stable logical location
// in a manifest. Version is the requirement as written in that location,
// before effective-model resolution or inheritance. Location is
// ecosystem-specific and should be treated as an opaque identity.
type Declaration struct {
	Name    string
	Version string
	Scope   Scope
	// Direct reports whether the manifest declares the package as a direct
	// dependency rather than a generated or transitive requirement.
	Direct bool
	// PURL identifies the declared package without a version. Parsers may set
	// it when a file can contain references from more than one ecosystem.
	PURL string
	// Ecosystem is the declaration's ecosystem name, in the same form as
	// ParseResult.Ecosystem. A parser sets it when the package belongs to a
	// different ecosystem than the file. Parse fills in the file's ecosystem
	// otherwise and leaves it empty when NoPURL is set.
	Ecosystem string
	// NoPURL marks a source-only entry whose package identity is unknown.
	// Parse leaves its PURL empty.
	NoPURL   bool
	Location string
	Source   Source
	// Extras lists the optional features requested with the declaration as
	// written.
	Extras []string `json:",omitempty"`
	// Marker is the environment marker that conditions the declaration as
	// written. It is not evaluated.
	Marker string `json:",omitempty"`
	// Requirement is the original requirement text, when the format writes
	// the declaration as one string, such as a PEP 508 requirement.
	Requirement string `json:",omitempty"`
}

// RequirementKind identifies the role of a declared constraint.
type RequirementKind string

const (
	RequirementRuntime        RequirementKind = "runtime"
	RequirementToolchain      RequirementKind = "toolchain"
	RequirementPackageManager RequirementKind = "package-manager"
	RequirementEdition        RequirementKind = "edition"
)

// Requirement describes a constraint declared by a package, independent of dependencies.
type Requirement struct {
	Kind       RequirementKind
	Name       string
	Constraint string
}

// ExtractionStatus describes whether a parser could extract its recognized
// dependency declarations. It does not describe evaluated build-time behavior.
type ExtractionStatus string

const (
	ExtractionUnspecified ExtractionStatus = ""
	ExtractionComplete    ExtractionStatus = "complete"
	ExtractionPartial     ExtractionStatus = "partial"
)

// Diagnostic describes a problem encountered during partial extraction.
type Diagnostic struct {
	Location string
	Message  string
}

// Include is a file that a manifest pulls in, such as "-r base.txt" in a pip
// requirements file.
type Include struct {
	// Path is the file as written. A relative path is relative to the directory
	// of the manifest that names it. It can be a URL, without its credentials.
	Path string
	// Constraint reports that the file only limits the versions of packages
	// that something else requires, as with pip's -c.
	Constraint bool
}

// Result is the output of a single parser.
type Result struct {
	// Ecosystem overrides the ecosystem implied by the filename, for formats
	// that share a filename with another ecosystem and are told apart by
	// their content.
	Ecosystem string
	// Name is the package's own name as declared in the manifest, when
	// the format has one. Empty for lockfiles and for manifest formats
	// that only list dependencies (Gemfile, requirements.txt, etc.).
	Name string
	// Version is the package's own version as declared in the manifest.
	Version string
	// Licenses holds the package's declared license values, without
	// normalization.
	Licenses []string
	// LicenseFile is a manifest-relative path to a declared license file.
	LicenseFile string
	// Requirements lists declared constraints in source form, including explicit empty strings.
	Requirements []Requirement
	// Digest is a file-level verification value whose meaning is defined by
	// the manifest format. It does not apply to individual dependencies.
	Digest       string
	Dependencies []Dependency
	Declarations []Declaration
	// Replacements holds replace or override directives in source order.
	Replacements []Replacement
	// Registries holds registry redirection configuration in source order.
	Registries []Registry
	// Includes lists the files the manifest pulls in, in source order.
	Includes []Include
	// Sources preserves manifest-level source declarations in source order.
	// These entries are configuration, not evidence that any dependency was
	// resolved from a particular source.
	Sources []Source
	// Scripts maps declared hook or task names to ordered commands or script paths.
	Scripts map[string][]string
	// Publication holds settings that affect publishing this package.
	Publication Publication
	// Metadata holds descriptive package fields.
	Metadata Metadata
	// ExtractionStatus is unspecified for parsers not reporting completeness.
	ExtractionStatus ExtractionStatus `json:",omitempty"`
	// Diagnostics reports incomplete extraction.
	Diagnostics []Diagnostic
}

// Parser is the interface implemented by all manifest parsers.
type Parser interface {
	Parse(filename string, content []byte) (*Result, error)
}

// FSRootParser is optionally implemented by parsers that can consult
// neighbouring files on disk (e.g. pom.xml following <relativePath> to a
// parent). The fsRoot argument bounds that lookup; an empty string means
// no filesystem access.
type FSRootParser interface {
	ParseInRoot(filename string, content []byte, fsRoot string) (*Result, error)
}

// IncludeParser is optionally implemented by parsers of formats that can
// include other files of the same format (e.g. requirements.txt with -r). It
// lets repository discovery follow the includes.
type IncludeParser interface {
	Includes(content []byte) []Include
}

// ParseError is returned when parsing fails.
type ParseError struct {
	Filename string
	Err      error
}

func (e *ParseError) Error() string {
	return "failed to parse " + e.Filename + ": " + e.Err.Error()
}

func (e *ParseError) Unwrap() error {
	return e.Err
}
