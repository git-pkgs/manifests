// Package terraform parses Terraform and OpenTofu dependency files.
package terraform

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// .terraform.lock.hcl - provider lockfile written by terraform init and tofu init
	core.Register("terraform", core.Lockfile, &lockParser{}, core.ExactMatch(".terraform.lock.hcl"))
}

type lockParser struct{}

// Parse reads the provider blocks of a dependency lock file. Module blocks are
// reserved by Terraform and ignored, as Terraform does.
func (p *lockParser) Parse(filename string, content []byte) (*core.Result, error) {
	body, err := parseHCL(content, false)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	seen := make(map[string]bool)
	for _, block := range body.blocks {
		if block.kind != "provider" || len(block.labels) != 1 {
			continue
		}
		addr := block.labels[0]
		host, name, ok := lockableProvider(addr)
		version, hasVersion := block.body.stringAttr("version")
		// Terraform rejects a second lock for the same provider, so the first is kept.
		if !ok || !hasVersion || version == "" || seen[addr] {
			continue
		}
		seen[addr] = true
		dep := core.Dependency{
			Name:        name,
			Version:     version,
			Scope:       core.Runtime,
			RegistryURL: "https://" + host,
		}
		if constraints, ok := block.body.stringAttr("constraints"); ok && constraints != "" {
			dep.Requests = []core.DependencyRequest{{
				Name:       name,
				Constraint: constraints,
				Scope:      core.Runtime,
				Location:   "provider/" + url.PathEscape(addr),
			}}
		}
		for _, hash := range block.body.listAttr("hashes") {
			if artifact, ok := lockHash(hash); ok {
				dep.Artifacts = append(dep.Artifacts, artifact)
			}
		}
		deps = append(deps, dep)
	}
	return &core.Result{Dependencies: deps}, nil
}

// lockableProvider splits a normalized hostname/namespace/type address, skipping
// the built-in and legacy providers Terraform does not lock.
func lockableProvider(addr string) (host, name string, ok bool) {
	parts := strings.Split(addr, "/")
	if len(parts) != 3 || !isProviderHost(parts[0]) {
		return "", "", false
	}
	if !isProviderPart(parts[1]) || !isProviderPart(parts[2]) || parts[1] == "-" {
		return "", "", false
	}
	if parts[0] == "terraform.io" && parts[1] == "builtin" {
		return "", "", false
	}
	return parts[0], parts[1] + "/" + parts[2], true
}

// isProviderHost accepts a normalized hostname of dot-separated labels with an
// optional numeric port, so no userinfo, query, fragment or escape reaches RegistryURL.
func isProviderHost(host string) bool {
	if name, port, ok := strings.Cut(host, ":"); ok {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
		host = name
	}
	for _, label := range strings.Split(host, ".") {
		if !isProviderPart(label) || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}
	return true
}

func isProviderPart(part string) bool {
	if part == "" {
		return false
	}
	for _, r := range part {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// lockHash keeps the two hash schemes Terraform defines: h1 for the unpacked
// provider package and zh for the SHA-256 of its zip archive.
func lockHash(hash string) (core.ArtifactIntegrity, bool) {
	scheme, digest, ok := strings.Cut(hash, ":")
	if !ok || digest == "" {
		return core.ArtifactIntegrity{}, false
	}
	switch scheme {
	case "h1":
		return core.ArtifactIntegrity{Artifact: "package", Algorithm: scheme, Digest: digest}, true
	case "zh":
		return core.ArtifactIntegrity{Artifact: "zip", Algorithm: scheme, Digest: digest}, true
	}
	return core.ArtifactIntegrity{}, false
}
