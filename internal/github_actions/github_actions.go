package github_actions

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
	"github.com/git-pkgs/purl"

	"go.yaml.in/yaml/v3"
)

func init() {
	core.Register("github-actions", core.Manifest, &githubWorkflowParser{}, core.CustomMatch(githubWorkflowMatch))
}

// githubWorkflowMatch matches GitHub workflow files in .github/workflows/
func githubWorkflowMatch(filename string) bool {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)

	// Check extension first
	if ext != ".yml" && ext != ".yaml" {
		return false
	}

	if base == "action.yml" || base == "action.yaml" {
		return true
	}

	// Check if in .github/workflows directory
	dir := filepath.Dir(filename)
	if strings.HasSuffix(dir, ".github/workflows") ||
		strings.HasSuffix(dir, ".github\\workflows") ||
		dir == ".github/workflows" ||
		dir == ".github\\workflows" {
		return true
	}

	// Also match just the filename for testing
	return base == "workflow.yml" || base == "workflow.yaml"
}

// githubWorkflowParser parses GitHub Actions workflow files.
type githubWorkflowParser struct{}

type githubWorkflow struct {
	Runs struct {
		Using string       `yaml:"using"`
		Steps []githubStep `yaml:"steps"`
	} `yaml:"runs"`
	Jobs map[string]githubJob `yaml:"jobs"`
}

type githubJob struct {
	Container any            `yaml:"container"`
	Services  map[string]any `yaml:"services"`
	Steps     []githubStep   `yaml:"steps"`
}

type githubStep struct {
	Uses string `yaml:"uses"`
}

func (p *githubWorkflowParser) Parse(filename string, content []byte) (*core.Result, error) {
	var workflow githubWorkflow
	if err := yaml.Unmarshal(content, &workflow); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}

	var deps []core.Dependency
	var declarations []core.Declaration
	seen := make(map[string]bool)
	locations := make(map[string]int)

	if workflow.Runs.Using == "composite" {
		deps = collectStepActions("runs", workflow.Runs.Steps, deps, &declarations, seen, locations)
	}

	for jobName, job := range workflow.Jobs {
		deps = collectStepActions("jobs/"+url.PathEscape(jobName), job.Steps, deps, &declarations, seen, locations)
		deps = collectContainerImage(job.Container, deps, seen)
		deps = collectServiceImages(job.Services, deps, seen)
	}

	return &core.Result{Dependencies: deps, Declarations: declarations}, nil
}

// collectStepActions extracts action dependencies and source declarations
// from job steps.
func collectStepActions(
	prefix string,
	steps []githubStep,
	deps []core.Dependency,
	declarations *[]core.Declaration,
	seen map[string]bool,
	locations map[string]int,
) []core.Dependency {
	for _, step := range steps {
		if step.Uses == "" || strings.Contains(step.Uses, "${{") {
			continue
		}
		if image, ok := strings.CutPrefix(step.Uses, "docker://"); ok {
			deps = appendDockerDep(image, deps, seen)
			continue
		}

		name, version := parseGitHubAction(step.Uses)
		if name == "" {
			continue
		}
		location := core.NextLocation(locations, prefix+"/steps/"+url.PathEscape(name))
		*declarations = append(*declarations, core.Declaration{
			Name:     name,
			Version:  version,
			Scope:    core.Runtime,
			Direct:   true,
			Location: location,
		})

		key := name + "@" + version
		if seen[key] {
			continue
		}
		seen[key] = true

		deps = append(deps, core.Dependency{
			Name:    name,
			Version: version,
			Scope:   core.Runtime,
			Direct:  true,
		})
	}
	return deps
}

// collectContainerImage extracts a Docker dependency from a job's container field.
func collectContainerImage(container any, deps []core.Dependency, seen map[string]bool) []core.Dependency {
	if container == nil {
		return deps
	}

	image := extractImageRef(container)
	if image == "" || strings.Contains(image, "$") {
		return deps
	}

	return appendDockerDep(image, deps, seen)
}

// collectServiceImages extracts Docker dependencies from a job's services.
func collectServiceImages(services map[string]any, deps []core.Dependency, seen map[string]bool) []core.Dependency {
	for _, service := range services {
		image := extractImageRef(service)
		if image == "" || strings.Contains(image, "$") {
			continue
		}
		deps = appendDockerDep(image, deps, seen)
	}
	return deps
}

// extractImageRef pulls a Docker image string from either a plain string or a map with an "image" key.
func extractImageRef(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case map[string]any:
		if img, ok := c["image"].(string); ok {
			return img
		}
	}
	return ""
}

// appendDockerDep parses a Docker image reference and appends it as a dependency if not already seen.
func appendDockerDep(image string, deps []core.Dependency, seen map[string]bool) []core.Dependency {
	name, version := core.ParseDockerImage(image)
	if name == "" {
		return deps
	}

	key := "docker://" + name + "@" + version
	if seen[key] {
		return deps
	}
	seen[key] = true

	return append(deps, core.Dependency{
		Name:      "docker://" + name,
		Version:   version,
		Scope:     core.Runtime,
		Direct:    true,
		Ecosystem: "docker",
		PURL:      purl.BuildPURLString("docker", name, "", ""),
	})
}

// parseGitHubAction parses a GitHub Action reference.
// Formats: owner/repo@ref, owner/repo/path@ref
func parseGitHubAction(uses string) (name, version string) {
	// Skip local actions
	if strings.HasPrefix(uses, "./") || strings.HasPrefix(uses, "../") {
		return "", ""
	}

	// Parse owner/repo@ref or owner/repo/path@ref
	if idx := strings.Index(uses, "@"); idx > 0 {
		return uses[:idx], uses[idx+1:]
	}

	return uses, ""
}
