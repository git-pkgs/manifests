package flix

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/manifests/internal/core"
)

type lockParser struct{}

type lockEntry struct {
	TOML string  `toml:"toml"`
	FPKG *string `toml:"fpkg"`
}

// Flix's lock reader skips unrecognized IDs. Unlike older manifests,
// a format 1 ID cannot contain dots in the repository name.
func knownLockID(name string) bool {
	return githubID.MatchString(name) && !strings.Contains(name, ".")
}

// Struct decoding folds case, and map decoding can ignore a non-table.
// Check the original keys so malformed records cannot disappear silently.
func validLockKey(meta toml.MetaData, key toml.Key) bool {
	switch key[0] {
	case "lock":
		return len(key) == 1 || (len(key) == 2 && key[1] == "version")
	case "packages":
		if len(key) > 1 && !knownLockID(key[1]) {
			return true
		}
		if len(key) <= 3 {
			return meta.Type(key...) == "Hash"
		}
		return len(key) == 4 && (key[3] == "toml" || key[3] == "fpkg")
	}
	return false
}

func (lockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock struct {
		Lock struct {
			Version *int64 `toml:"version"`
		} `toml:"lock"`
		Packages map[string]toml.Primitive `toml:"packages"`
	}
	meta, err := toml.Decode(string(content), &lock)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	for _, key := range meta.Keys() {
		if !validLockKey(meta, key) {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("invalid packages.lock key or type for %s", key)}
		}
	}
	if lock.Lock.Version == nil {
		return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("missing lock.version")}
	}
	if *lock.Lock.Version != 1 {
		return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("unsupported packages.lock version %d", *lock.Lock.Version)}
	}

	// Resolution can inspect several versions of one package. None of the
	// records establishes which version was selected or whether it was direct.
	var deps []core.Dependency
	for _, name := range slices.Sorted(maps.Keys(lock.Packages)) {
		if !knownLockID(name) {
			continue
		}
		var versions map[string]lockEntry
		if err := meta.PrimitiveDecode(lock.Packages[name], &versions); err != nil {
			return nil, &core.ParseError{Filename: filename, Err: err}
		}
		for _, version := range slices.Sorted(maps.Keys(versions)) {
			dep, err := githubDependency(name, version, core.Supplement)
			if err != nil {
				return nil, &core.ParseError{Filename: filename, Err: err}
			}
			entry := versions[version]
			dep.Artifacts, err = entry.artifacts()
			if err != nil {
				return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("packages.%q.%q: %w", name, version, err)}
			}
			if entry.FPKG != nil {
				dep.Integrity = *entry.FPKG
			}
			deps = append(deps, dep)
		}
	}
	return &core.Result{Dependencies: deps}, nil
}

// Lock format 1 writes SHA-256 digests as 64 lowercase hexadecimal digits.
var lockDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func (e lockEntry) artifacts() ([]core.ArtifactIntegrity, error) {
	if !lockDigest.MatchString(e.TOML) {
		return nil, fmt.Errorf("missing or invalid toml digest")
	}
	artifacts := []core.ArtifactIntegrity{lockArtifact("toml", e.TOML)}
	if e.FPKG != nil {
		if !lockDigest.MatchString(*e.FPKG) {
			return nil, fmt.Errorf("invalid fpkg digest")
		}
		artifacts = append(artifacts, lockArtifact("fpkg", *e.FPKG))
	}
	return artifacts, nil
}

func lockArtifact(name, value string) core.ArtifactIntegrity {
	algorithm, digest, _ := strings.Cut(value, ":")
	return core.ArtifactIntegrity{Artifact: name, Algorithm: algorithm, Digest: digest}
}
