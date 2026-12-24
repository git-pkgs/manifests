package cran

import (
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// Octave lowercases every keyword before it reads a description, so `name: x`
// is as valid as `Name: x`; octaveFields does the same for detection and parsing.
func octaveFields(fields map[string]string) map[string]string {
	lower := make(map[string]string, len(fields))
	for key, value := range fields {
		lower[strings.ToLower(key)] = value
	}
	return lower
}

// An Octave description names the package with Name, an R one with Package;
// a file with both or neither is read as R.
func isOctaveDescription(fields map[string]string) bool {
	_, octave := fields["name"]
	_, r := fields["package"]
	return octave && !r
}

func parseOctaveDescription(fields map[string]string) *core.Result {
	result := &core.Result{
		Ecosystem: "octave",
		Name:      fields["name"],
		Version:   fields["version"],
	}
	if license := strings.TrimSpace(fields["license"]); license != "" {
		result.Licenses = []string{license}
	}
	for _, dep := range parseRPackageList(fields["depends"]) {
		if strings.EqualFold(dep.Name, "octave") {
			result.Requirements = append(result.Requirements, core.Requirement{
				Kind:       core.RequirementRuntime,
				Name:       "octave",
				Constraint: dep.Version,
			})
			continue
		}
		dep.Scope = core.Runtime
		dep.Direct = true
		result.Dependencies = append(result.Dependencies, dep)
	}
	return result
}
