package maven

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// build.sbt.lock - lockfile (sbt-dependency-lock plugin)
	core.Register("maven", core.Lockfile, &sbtLockParser{}, core.ExactMatch("build.sbt.lock"))
}

// sbtLockVersion is the only lockVersion sbt-dependency-lock has written.
const sbtLockVersion = 1

type sbtLockParser struct{}

type sbtLockFile struct {
	LockVersion  *int `json:"lockVersion"`
	Dependencies []struct {
		Org       string `json:"org"`
		Name      string `json:"name"`
		Version   string `json:"version"`
		Artifacts []struct {
			Name string `json:"name"`
			Hash string `json:"hash"`
		} `json:"artifacts"`
		Configurations []string `json:"configurations"`
	} `json:"dependencies"`
}

func (p *sbtLockParser) Parse(filename string, content []byte) (*core.Result, error) {
	var lock sbtLockFile
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	if lock.LockVersion == nil || *lock.LockVersion != sbtLockVersion {
		return nil, &core.ParseError{Filename: filename, Err: fmt.Errorf("unsupported build.sbt.lock lockVersion")}
	}

	deps := make([]core.Dependency, 0, len(lock.Dependencies))
	seen := make(map[string]bool)
	for _, entry := range lock.Dependencies {
		org, name, version := strings.TrimSpace(entry.Org), strings.TrimSpace(entry.Name), strings.TrimSpace(entry.Version)
		if org == "" || name == "" || version == "" {
			continue
		}
		key := org + ":" + name + "@" + version
		if seen[key] {
			continue
		}
		seen[key] = true
		dep := core.Dependency{
			Name:    org + ":" + name,
			Version: version,
			Scope:   sbtLockScope(entry.Configurations),
		}
		var jarIntegrity []string
		for _, artifact := range entry.Artifacts {
			algorithm, digest, ok := strings.Cut(artifact.Hash, ":")
			if !ok || algorithm == "" || digest == "" {
				continue
			}
			dep.Artifacts = append(dep.Artifacts, core.ArtifactIntegrity{Artifact: artifact.Name, Algorithm: algorithm, Digest: digest})
			if artifact.Name == name+".jar" {
				jarIntegrity = append(jarIntegrity, algorithm+"-"+digest)
			}
		}
		// A classified jar of type jar is also written as <name>.jar, so two of them are ambiguous.
		if len(jarIntegrity) == 1 {
			dep.Integrity = jarIntegrity[0]
		}
		deps = append(deps, dep)
	}
	return &core.Result{Dependencies: deps}, nil
}

// sbtLockScope picks the widest scope among the configurations a module was resolved in.
func sbtLockScope(configurations []string) core.Scope {
	scope := core.Scope("")
	for _, configuration := range configurations {
		switch configuration {
		case "test":
			if scope == "" {
				scope = core.Test
			}
		case "provided", "optional":
			if scope == "" || scope == core.Test {
				scope = core.Optional
			}
		default:
			return core.Runtime
		}
	}
	if scope == "" {
		return core.Runtime
	}
	return scope
}
