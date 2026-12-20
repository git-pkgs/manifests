package core

import (
	"strconv"
	"strings"
)

// NextLocation returns base with a numeric suffix when seen already contains
// it, so repeated declarations at the same logical position stay addressable.
func NextLocation(seen map[string]int, base string) string {
	seen[base]++
	if seen[base] > 1 {
		return base + "/" + strconv.Itoa(seen[base])
	}
	return base
}

// LeadingSpaces returns the number of space characters at the start of line.
func LeadingSpaces(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

// IsYAMLComment reports whether line holds only a YAML comment.
func IsYAMLComment(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " "), "#")
}

// ForEachLine iterates over lines in content without allocating a slice.
func ForEachLine(content string, fn func(line string) bool) {
	for len(content) > 0 {
		idx := strings.IndexByte(content, '\n')
		var line string
		if idx < 0 {
			line = content
			content = ""
		} else {
			line = content[:idx]
			content = content[idx+1:]
		}
		if !fn(strings.TrimSuffix(line, "\r")) {
			return
		}
	}
}

const (
	estimateBytesPerDep = 50
	minEstimatedDeps    = 4
	maxEstimatedDeps    = 1000
)

// EstimateDeps estimates the number of dependencies based on file size.
func EstimateDeps(size int) int {
	estimate := size / estimateBytesPerDep
	if estimate < minEstimatedDeps {
		return minEstimatedDeps
	}
	if estimate > maxEstimatedDeps {
		return maxEstimatedDeps
	}
	return estimate
}

// ExtractQuotedValue extracts value from lines like: key = "value"
func ExtractQuotedValue(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	rest := line[len(prefix):]
	if len(rest) < 2 || rest[0] != '"' {
		return "", false
	}
	end := strings.IndexByte(rest[1:], '"')
	if end < 0 {
		return "", false
	}
	return rest[1 : end+1], true
}

// ParseDockerImage parses a Docker image reference like "nginx:1.19" or "nginx@sha256:abc".
// When both tag and digest are present (nginx:1.19@sha256:abc), the digest is used as version
// and the tag is stripped from the name.
func ParseDockerImage(image string) (name, version string) {
	// Handle digest format: image@sha256:abc or image:tag@sha256:abc
	if idx := strings.Index(image, "@"); idx > 0 {
		namePart := image[:idx]
		version = image[idx+1:]

		// Strip tag from name if present (e.g., node:6@sha256:... -> node)
		if tagIdx := strings.LastIndex(namePart, ":"); tagIdx > 0 {
			// Make sure we're not stripping a port or registry (e.g., registry.io:5000/image)
			afterColon := namePart[tagIdx+1:]
			if !strings.Contains(afterColon, "/") {
				namePart = namePart[:tagIdx]
			}
		}
		return namePart, version
	}

	// Handle tag format: image:tag
	if idx := strings.LastIndex(image, ":"); idx > 0 {
		// Make sure we're not stripping a port (e.g., registry.io:5000/image)
		afterColon := image[idx+1:]
		if !strings.Contains(afterColon, "/") {
			return image[:idx], image[idx+1:]
		}
	}

	// No tag or digest, default to latest
	return image, "latest"
}

// WithoutCredentials removes userinfo from an http or https URL, with or
// without a git+ prefix. The userinfo of an ssh URL starts with its login
// name, so other schemes keep the name and lose only a password.
func WithoutCredentials(raw string) string {
	raw = strings.TrimSpace(raw)
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return raw
	}
	switch strings.TrimPrefix(strings.ToLower(scheme), "git+") {
	case "http", "https":
		return RegistryURL(raw)
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return raw
	}
	user, _, hasPassword := strings.Cut(authority[:at], ":")
	if !hasPassword {
		return raw
	}
	return scheme + "://" + user + rest[at:]
}

// RegistryURL trims raw and removes any userinfo from its authority, so a
// configured URL can be returned without the credentials it embeds.
func RegistryURL(raw string) string {
	raw = strings.TrimSpace(raw)
	authority := 0
	if scheme := strings.Index(raw, "://"); scheme >= 0 {
		authority = scheme + len("://")
	} else if strings.HasPrefix(raw, "//") {
		authority = len("//")
	} else {
		return raw
	}
	end := len(raw)
	if i := strings.IndexAny(raw[authority:], "/?#"); i >= 0 {
		end = authority + i
	}
	if at := strings.LastIndexByte(raw[authority:end], '@'); at >= 0 {
		return raw[:authority] + raw[authority+at+1:]
	}
	return raw
}

// AppendPreferredDependency keeps the first entry per package, preferring
// direct dependencies over transitive ones and known relationships over unknowns.
func AppendPreferredDependency(deps []Dependency, positions map[string]int, dep Dependency) []Dependency {
	if i, ok := positions[dep.Name]; ok {
		prev := deps[i]
		if !prev.Direct && (dep.Direct || !prev.DirectKnown && dep.DirectKnown) {
			deps[i] = dep
		}
		return deps
	}
	positions[dep.Name] = len(deps)
	return append(deps, dep)
}
