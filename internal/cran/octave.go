package cran

import (
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// An Octave package description names the package with Name; an R one uses
// Package. A file with both fields is read as R, and a file with neither is
// still read as R, as before.
func isOctaveDescription(fields map[string]string) bool {
	_, octave := fields["Name"]
	_, r := fields["Package"]
	return octave && !r
}

func parseOctaveDescription(fields map[string]string) *core.Result {
	result := &core.Result{
		Ecosystem: "octave",
		Name:      fields["Name"],
		Version:   fields["Version"],
	}
	if license := strings.TrimSpace(fields["License"]); license != "" {
		result.Licenses = []string{license}
	}
	for _, dep := range parseRPackageList(fields["Depends"]) {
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
	for _, dep := range parseRPackageList(fields["BuildRequires"]) {
		dep.Scope = core.Build
		dep.Direct = true
		result.Dependencies = append(result.Dependencies, dep)
	}
	return result
}
