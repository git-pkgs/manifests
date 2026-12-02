// Package buf extracts external Protobuf module dependencies from Buf configuration.
package buf

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/git-pkgs/manifests/internal/core"
	"go.yaml.in/yaml/v3"
)

func init() {
	core.Register("buf", core.Manifest, parser{kind: core.Manifest}, core.ExactMatch("buf.yaml"))
	core.Register("buf", core.Lockfile, parser{kind: core.Lockfile}, core.ExactMatch("buf.lock"))
}

type parser struct{ kind core.Kind }

func (p parser) Parse(filename string, content []byte) (*core.Result, error) {
	var doc struct {
		Version string      `yaml:"version"`
		Deps    []yaml.Node `yaml:"deps"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	// Buf treats versionless lockfiles as v1beta1; manifests require a version.
	if p.kind == core.Lockfile && doc.Version == "" {
		doc.Version = "v1beta1"
	}
	switch doc.Version {
	case "v1beta1", "v1", "v2":
	default:
		return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("unsupported Buf version %q", doc.Version)}
	}

	result := &core.Result{}
	for _, entry := range doc.Deps {
		var name, ref, digest string
		if p.kind == core.Manifest {
			var raw string
			if err := entry.Decode(&raw); err != nil {
				continue
			}
			name, ref = manifestRef(raw)
		} else {
			name, ref, digest = lockPin(entry, doc.Version)
		}
		if name == "" {
			continue
		}
		result.Dependencies = append(result.Dependencies, core.Dependency{
			Name: name, Version: ref, Integrity: digest, Scope: core.Build,
			Direct: p.kind == core.Manifest,
		})
	}
	return result, nil
}

// A reference follows the module, not the registry. The registry itself may
// include a port (registry.example:8443/owner/module:ref).
func manifestRef(s string) (name, ref string) {
	registry, rest, ok := strings.Cut(s, "/")
	if !ok {
		return "", ""
	}
	module, ref, pinned := strings.Cut(rest, ":")
	if pinned && (ref == "" || strings.Contains(ref, ":") || strings.IndexFunc(ref, unicode.IsSpace) >= 0) {
		return "", ""
	}
	owner, repository, ok := strings.Cut(module, "/")
	if !ok {
		return "", ""
	}
	return moduleName(registry, owner, repository), ref
}

func lockPin(entry yaml.Node, version string) (name, commit, digest string) {
	var pin struct {
		Name, Remote, Owner, Repository, Commit, Digest string
	}
	if err := entry.Decode(&pin); err != nil || !isCommitID(pin.Commit) {
		return "", "", ""
	}
	if version == "v2" {
		var ref string
		name, ref = manifestRef(pin.Name)
		if ref != "" {
			return "", "", ""
		}
	} else {
		name = moduleName(pin.Remote, pin.Owner, pin.Repository)
	}
	return name, pin.Commit, pin.Digest
}

// Buf commit IDs are UUIDs written as 32 hex digits without dashes.
func isCommitID(s string) bool {
	var id [16]byte
	if len(s) != hex.EncodedLen(len(id)) {
		return false
	}
	_, err := hex.Decode(id[:], []byte(s))
	return err == nil
}

func moduleName(registry, owner, repository string) string {
	if registry == "" || registry == "." || registry == ".." || strings.ContainsAny(registry, "/?#@\\") {
		return ""
	}
	u, err := url.Parse("//" + registry)
	if err != nil || u.Hostname() == "" || u.Host != registry {
		return ""
	}
	for _, part := range []string{owner, repository} {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "/:?#@\\") || strings.IndexFunc(part, unicode.IsSpace) >= 0 {
			return ""
		}
	}
	return registry + "/" + owner + "/" + repository
}
