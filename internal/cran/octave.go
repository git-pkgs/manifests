package cran

import (
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// parseOctaveFields reads a description line by line as Octave's
// get_description.m does: a keyword is lowercased and trimmed, so `Name : x`
// is valid, a line starting with # is a comment, and the first occurrence of a
// keyword wins, while the continuation lines of a repeat are appended to it.
func parseOctaveFields(text string) map[string]string {
	fields := make(map[string]string)
	var key string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "" || line[0] == '#':
		case line[0] == ' ' || line[0] == '\t':
			if value := strings.TrimSpace(line); key != "" && value != "" {
				fields[key] += " " + value
			}
		default:
			colon := strings.Index(line, ":")
			if colon <= 0 {
				continue
			}
			key = strings.ToLower(strings.TrimSpace(line[:colon]))
			if _, seen := fields[key]; !seen {
				fields[key] = strings.TrimSpace(line[colon+1:])
			}
		}
	}
	return fields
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
		Name:      strings.ToLower(fields["name"]),
		Version:   fields["version"],
	}
	if license := strings.TrimSpace(fields["license"]); license != "" {
		result.Licenses = []string{license}
	}
	for _, dep := range parseRPackageList(strings.ToLower(fields["depends"])) {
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
