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

// An Octave package description names the package with Name; an R one uses
// Package. A file with both fields is read as R, and a file with neither is
// still read as R, as before. fields must come from octaveFields.
func isOctaveDescription(fields map[string]string) bool {
	_, octave := fields["name"]
	_, r := fields["package"]
	return octave && !r
}

// parseOctaveDescription reads fields as returned by octaveFields.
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
