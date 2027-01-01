package terraform

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"
)

func init() {
	// *.tf and *.tofu - module calls and required_providers in Terraform or OpenTofu configuration
	core.Register("terraform", core.Manifest, &configParser{}, core.SuffixMatch(".tf", ".tofu"))
}

const (
	terraformRegistryHost = "registry.terraform.io"
	opentofuRegistryHost  = "registry.opentofu.org"
)

var (
	moduleRegistryName   = regexp.MustCompile(`^[0-9A-Za-z](?:[0-9A-Za-z_-]{0,62}[0-9A-Za-z])?$`)
	moduleRegistrySystem = regexp.MustCompile(`^[0-9a-z]{1,64}$`)
	gitSSHAddress        = regexp.MustCompile(`^git@([^:/]+):/?(.+)$`)
)

type configParser struct{}

type configEntry struct {
	declaration core.Declaration
	registryURL string
}

// Parse reads the top-level module blocks and terraform { required_providers } entries of one
// configuration file. Nothing is evaluated and no other file in the directory is read.
func (p *configParser) Parse(filename string, content []byte) (*core.Result, error) {
	body, err := parseHCL(content, true)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	defaultHost := ""
	if strings.HasSuffix(filepath.ToSlash(filename), ".tofu") {
		// OpenTofu resolves a hostless address against its own registry.
		defaultHost = opentofuRegistryHost
	}

	var entries []configEntry
	locations := make(map[string]int)
	for _, block := range body.blocks {
		switch {
		case block.kind == "module" && len(block.labels) == 1:
			if entry, ok := moduleEntry(block.labels[0], block.body, defaultHost); ok {
				entry.declaration.Location = core.NextLocation(locations, "module/"+url.PathEscape(block.labels[0]))
				entries = append(entries, entry)
			}
		case block.kind == "terraform" && len(block.labels) == 0:
			for _, nested := range block.body.blocks {
				if nested.kind != "required_providers" || len(nested.labels) != 0 {
					continue
				}
				for _, name := range nested.body.order {
					if entry, ok := providerEntry(name, nested.body.attrs[name], defaultHost); ok {
						entry.declaration.Location = core.NextLocation(locations, "terraform/required_providers/"+url.PathEscape(name))
						entries = append(entries, entry)
					}
				}
			}
		}
	}

	declarations := make([]core.Declaration, 0, len(entries))
	var deps []core.Dependency
	seen := make(map[string]bool)
	for _, entry := range entries {
		d := entry.declaration
		declarations = append(declarations, d)
		key := d.Name + "\x00" + entry.registryURL + "\x00" + d.Source.Value
		if seen[key] {
			continue
		}
		seen[key] = true
		deps = append(deps, core.Dependency{
			Name:        d.Name,
			Version:     d.Version,
			Scope:       d.Scope,
			Direct:      true,
			PURL:        d.PURL,
			NoPURL:      d.NoPURL,
			RegistryURL: entry.registryURL,
			Source:      d.Source,
		})
	}
	if len(declarations) == 0 {
		declarations = nil
	}
	return &core.Result{Dependencies: deps, Declarations: declarations}, nil
}

// registryEntry names a registry package. Only a host other than registry.terraform.io,
// written or implied, sets RegistryURL and the PURL's repository_url.
func registryEntry(name, version, host string) configEntry {
	entry := configEntry{declaration: core.Declaration{Name: name, Version: version, Scope: core.Runtime, Direct: true}}
	if host != "" && host != terraformRegistryHost {
		entry.registryURL = "https://" + host
	}
	entry.declaration.PURL = purl.BuildPURLString("terraform", name, "", entry.registryURL)
	return entry
}

// moduleEntry classifies a module source as Terraform does: a local path, then a registry
// address, then a remote package. A version applies only to a registry module.
func moduleEntry(label string, body *hclBody, defaultHost string) (configEntry, bool) {
	source, ok := body.stringAttr("source")
	if !ok || source == "" {
		return configEntry{}, false
	}
	if isLocalModuleSource(source) {
		return sourceEntry(label, core.Source{Kind: core.SourcePath, Value: source}), true
	}
	if host, name, ok := moduleRegistryAddress(source); ok {
		if host == "" {
			host = defaultHost
		}
		version, _ := body.stringAttr("version")
		return registryEntry(name, version, host), true
	}
	if src, ok := remoteModuleSource(source); ok {
		return sourceEntry(label, src), true
	}
	return configEntry{}, false
}

func sourceEntry(label string, source core.Source) configEntry {
	return configEntry{declaration: core.Declaration{Name: label, Scope: core.Runtime, Direct: true, NoPURL: true, Source: source}}
}

func isLocalModuleSource(source string) bool {
	for _, prefix := range []string{"./", "../", `.\`, `..\`} {
		if strings.HasPrefix(source, prefix) {
			return true
		}
	}
	return false
}

// moduleRegistryAddress reads [hostname/]namespace/name/system[//subdir], returning an empty
// host for the default registry.
func moduleRegistryAddress(source string) (host, name string, ok bool) {
	pkg, _, _ := splitModuleSubdir(source)
	// A registry address cannot carry a query.
	if strings.Contains(source, "?") {
		return "", "", false
	}
	parts := strings.Split(pkg, "/")
	if len(parts) == 4 {
		host = strings.ToLower(parts[0])
		// github.com and bitbucket.org are reserved for Git, and Terraform requires a dot.
		if !isProviderHost(host) || !strings.Contains(host, ".") || strings.Contains(host, "--") ||
			host == "github.com" || host == "bitbucket.org" {
			return "", "", false
		}
		parts = parts[1:]
	}
	if len(parts) != 3 || !moduleRegistryName.MatchString(parts[0]) || !moduleRegistryName.MatchString(parts[1]) ||
		!moduleRegistrySystem.MatchString(parts[2]) {
		return "", "", false
	}
	return host, strings.Join(parts, "/"), true
}

// splitModuleSubdir separates the query, then a //subdir suffix that is not part of a
// scheme's ://, so no query text can reach the subdirectory.
func splitModuleSubdir(source string) (pkg, subdir, query string) {
	pkg, query, _ = strings.Cut(source, "?")
	offset := 0
	if i := strings.Index(pkg, "://"); i >= 0 {
		offset = i + 3
	}
	i := strings.Index(pkg[offset:], "//")
	if i < 0 {
		return pkg, "", query
	}
	i += offset
	return pkg[:i], pkg[i+2:], query
}

// remoteModuleSource reads a Git, GitHub, Bitbucket or other remote source. Only a Git
// ref is kept from the query, since go-getter also reads keys such as sshkey from it.
func remoteModuleSource(source string) (core.Source, bool) {
	getter, address, forced := strings.Cut(source, "::")
	if !forced {
		getter, address = "", source
	} else if getter == "" || strings.ContainsAny(getter, "/:") {
		return core.Source{}, false
	}
	address, subdir, rawQuery := splitModuleSubdir(address)
	query, _ := url.ParseQuery(rawQuery)

	// Terraform applies its shorthand detectors after removing a forced getter.
	switch {
	case (getter == "" || getter == "git") && (strings.HasPrefix(address, "github.com/") || strings.HasPrefix(address, "bitbucket.org/")):
		parts := strings.Split(address, "/")
		if len(parts) < 3 || parts[1] == "" || parts[2] == "" {
			return core.Source{}, false
		}
		if len(parts) > 3 {
			subdir = joinSubdir(strings.Join(parts[3:], "/"), subdir)
		}
		getter, address = "git", "https://"+strings.Join(parts[:3], "/")
		if !strings.HasSuffix(address, ".git") {
			address += ".git"
		}
	case (getter == "" || getter == "git") && gitSSHAddress.MatchString(address):
		m := gitSSHAddress.FindStringSubmatch(address)
		getter, address = "git", "ssh://git@"+m[1]+"/"+m[2]
	case !strings.Contains(address, "://"):
		return core.Source{}, false
	case getter == "" && strings.HasPrefix(strings.ToLower(address), "git://"):
		// go-getter picks its Git getter from the git scheme.
		getter = "git"
	}

	address = core.WithoutCredentials(address)
	if getter == "git" {
		return core.Source{Kind: core.SourceGit, Value: address, Ref: query.Get("ref"), Rel: subdir}, true
	}
	if getter != "" {
		address = getter + "::" + address
	}
	return core.Source{Kind: core.SourceURL, Value: address, Rel: subdir}, true
}

func joinSubdir(first, second string) string {
	if second == "" {
		return first
	}
	return first + "/" + second
}

// providerEntry reads a required_providers entry in its object form or the legacy version
// string form. A missing source implies hashicorp/<local name>, or the built-in provider for
// the local name terraform, as Terraform does.
func providerEntry(localName string, value hclValue, defaultHost string) (configEntry, bool) {
	if !isProviderName(localName) {
		return configEntry{}, false
	}
	source, version := "", ""
	if constraint, ok := value.asString(); ok {
		version = constraint
	} else if value.literal && value.object != nil {
		if s, ok := value.object["source"].asString(); ok {
			source = s
		} else if _, present := value.object["source"]; present {
			return configEntry{}, false
		}
		version, _ = value.object["version"].asString()
	} else {
		return configEntry{}, false
	}
	if source == "" {
		if localName == "terraform" {
			return configEntry{}, false
		}
		source = "hashicorp/" + localName
	}
	host, name, ok := providerSource(source)
	if !ok {
		return configEntry{}, false
	}
	if host == "" {
		host = defaultHost
	}
	return registryEntry(name, version, host), true
}

// providerSource reads [[hostname/]namespace/]type, folding case as Terraform does, giving a
// bare type the hashicorp namespace and skipping built-in and legacy providers.
func providerSource(source string) (host, name string, ok bool) {
	parts := strings.Split(strings.ToLower(source), "/")
	if len(parts) == 1 {
		parts = []string{"hashicorp", parts[0]}
	}
	if len(parts) == 3 {
		if !isProviderHost(parts[0]) {
			return "", "", false
		}
		host, parts = parts[0], parts[1:]
	}
	if len(parts) != 2 || !isProviderName(parts[0]) || !isProviderName(parts[1]) {
		return "", "", false
	}
	if host == "terraform.io" && parts[0] == "builtin" {
		return "", "", false
	}
	return host, parts[0] + "/" + parts[1], true
}

// isProviderName applies Terraform's provider name rules: letters, digits and dashes, with
// no leading, trailing or doubled dash.
func isProviderName(part string) bool {
	return isProviderPart(part) && !strings.HasPrefix(part, "-") && !strings.HasSuffix(part, "-") &&
		!strings.Contains(part, "--")
}
