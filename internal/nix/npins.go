package nix

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/git-pkgs/manifests/internal/core"
)

func sourcesMatch(dir string) core.Matcher {
	return core.CustomMatch(func(filename string) bool {
		return filepath.Base(filename) == "sources.json" && filepath.Base(filepath.Dir(filename)) == dir
	})
}

// npinsParser reads the pins map. The top-level version describes the file format.
type npinsParser struct{}

type npinsPin struct {
	Repository struct {
		Owner    string `json:"owner"`
		Repo     string `json:"repo"`
		RepoPath string `json:"repo_path"`
	} `json:"repository"`
	Revision    string `json:"revision"`
	Version     string `json:"version"`
	ImageDigest string `json:"image_digest"`
	Hash        string `json:"hash"`
}

func (p *npinsParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock struct {
		Pins map[string]*npinsPin `json:"pins"`
	}
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	if lock.Pins == nil {
		return nil, &core.ParseError{Filename: filename, Err: errors.New("missing pins object")}
	}

	deps := make([]core.Dependency, 0, len(lock.Pins))
	for _, key := range slices.Sorted(maps.Keys(lock.Pins)) {
		pin := lock.Pins[key]
		if pin == nil {
			return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("null pin %q", key)}
		}
		name := cmp.Or(pin.Repository.RepoPath, key)
		if repo := pin.Repository; repo.Owner != "" && repo.Repo != "" {
			name = repo.Owner + "/" + repo.Repo
		}
		deps = append(deps, core.Dependency{
			Name:      name,
			Version:   cmp.Or(pin.Revision, pin.Version, pin.ImageDigest),
			Integrity: pin.Hash,
			Scope:     core.Runtime,
		})
	}
	return &core.Result{Dependencies: deps}, nil
}
