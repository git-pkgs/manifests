package pypi

import (
	"bytes"
	"path"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	// Python Core Metadata (PEP 241/314/345/566/639) - manifests in wheels and sdists
	core.Register("pypi", core.Manifest, &coreMetadataParser{},
		core.AnyMatch(
			core.ExactMatch("PKG-INFO"),
			core.CustomMatch(distInfoMetadataMatch),
		))
}

// distInfoMetadataMatch matches *.dist-info/METADATA paths from Python wheels
// and installed distributions without matching unrelated METADATA files.
func distInfoMetadataMatch(filename string) bool {
	name := strings.ReplaceAll(filename, `\`, "/")
	if path.Base(name) != "METADATA" {
		return false
	}
	dir := path.Base(path.Dir(name))
	return strings.HasSuffix(dir, ".dist-info") && len(dir) > len(".dist-info")
}

// coreMetadataParser parses Python Core Metadata files (*.dist-info/METADATA
// and PKG-INFO) as a pure function of the supplied bytes.
type coreMetadataParser struct{}

type coreMetadataHeader struct {
	name  string
	lines []string
}

func (p *coreMetadataParser) Parse(_ string, content []byte) (*core.Result, error) {
	headers, body := parseCoreMetadataMessage(content)

	result := &core.Result{}
	var (
		hasName                   bool
		hasVersion                bool
		hasSummary                bool
		hasHomepage               bool
		hasDescriptionContentType bool
		hasDescriptionHeader      bool
		descriptionHeader         string
		hasRequiresPython         bool
		classifiers               []string
		deps                      []core.Dependency
		declarations              []core.Declaration
		locations                 = make(map[string]int)
	)

	for _, header := range headers {
		switch header.name {
		case "name":
			if !hasName {
				result.Name = unfoldSingleLine(header.lines)
				hasName = true
			}
		case "version":
			if !hasVersion {
				result.Version = unfoldSingleLine(header.lines)
				hasVersion = true
			}
		case "summary":
			if !hasSummary {
				value := unfoldSingleLine(header.lines)
				if value == "UNKNOWN" {
					continue
				}
				result.Metadata.Summary = &value
				hasSummary = true
			}
		case "home-page":
			if !hasHomepage {
				value := unfoldSingleLine(header.lines)
				if value == "UNKNOWN" {
					continue
				}
				result.Metadata.Homepage = &value
				hasHomepage = true
			}
		case "description-content-type":
			if !hasDescriptionContentType {
				value := unfoldSingleLine(header.lines)
				result.Metadata.DescriptionContentType = &value
				hasDescriptionContentType = true
			}
		case "description":
			if !hasDescriptionHeader {
				descriptionHeader = unfoldMultiline(header.lines)
				hasDescriptionHeader = descriptionHeader != "UNKNOWN"
			}
		case "keywords":
			kw := parseCoreMetadataKeywords(unfoldSingleLine(header.lines))
			if result.Metadata.Keywords == nil {
				result.Metadata.Keywords = kw
			} else {
				result.Metadata.Keywords = append(result.Metadata.Keywords, kw...)
			}
		case "project-url":
			if link, ok := parseCoreMetadataProjectURL(unfoldSingleLine(header.lines)); ok {
				result.Metadata.Links = append(result.Metadata.Links, link)
			}
		case "license-expression":
			if value := unfoldSingleLine(header.lines); value != "" {
				result.Licenses = append(result.Licenses, value)
			}
		case "license":
			if value := unfoldMultiline(header.lines); value != "" && value != "UNKNOWN" {
				result.Licenses = append(result.Licenses, value)
			}
		case "license-file":
			if result.LicenseFile == "" {
				result.LicenseFile = unfoldSingleLine(header.lines)
			}
		case "classifier":
			if value := unfoldSingleLine(header.lines); value != "" {
				classifiers = append(classifiers, value)
			}
		case "requires-python":
			if !hasRequiresPython {
				result.Requirements = append(result.Requirements, core.Requirement{
					Kind:       core.RequirementRuntime,
					Name:       "python",
					Constraint: unfoldSingleLine(header.lines),
				})
				hasRequiresPython = true
			}
		case "requires-dist":
			text := unfoldSingleLine(header.lines)
			if requirement, ok := parsePEP508Requirement(text); ok {
				scope := coreMetadataDependencyScope(requirement.Marker)
				appendPEP508(&deps, &declarations, locations, "requires-dist", requirement, scope)
			}
		}
	}

	result.Licenses = append(result.Licenses, licenseClassifiers(classifiers)...)
	result.Dependencies = deps
	result.Declarations = declarations

	if body != "" {
		result.Metadata.Description = &body
	} else if hasDescriptionHeader {
		result.Metadata.Description = &descriptionHeader
	}

	return result, nil
}

// parseCoreMetadataMessage splits an RFC 822 style Core Metadata file into
// headers (preserving raw continuation lines) and the optional message body
// starting at a malformed header or following the first empty line.
func parseCoreMetadataMessage(content []byte) ([]coreMetadataHeader, string) {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(content), "\r\n", "\n")

	var headers []coreMetadataHeader
	var body string
	current := -1

	for pos := 0; pos < len(text); {
		nl := strings.IndexByte(text[pos:], '\n')
		var line string
		var next int
		if nl < 0 {
			line = text[pos:]
			next = len(text)
		} else {
			line = text[pos : pos+nl]
			next = pos + nl + 1
		}

		// A strictly empty line separates headers from the message body.
		// Whitespace-only lines may be continuations inside multiline headers
		// such as legacy Description or License fields.
		if line == "" {
			if next < len(text) {
				body = text[next:]
			}
			break
		}

		if line[0] == ' ' || line[0] == '\t' {
			if current >= 0 {
				headers[current].lines = append(headers[current].lines, line)
			}
			pos = next
			continue
		}

		key, value, ok := strings.Cut(line, ":")
		if ok && isRFC822HeaderName(key) {
			headers = append(headers, coreMetadataHeader{
				name:  strings.ToLower(key),
				lines: []string{value},
			})
			current = len(headers) - 1
		} else {
			body = text[pos:]
			break
		}
		pos = next
	}

	return headers, body
}

func isRFC822HeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if c < 33 || c > 126 || c == ':' {
			return false
		}
	}
	return true
}

// unfoldSingleLine unfolds a folded RFC 822 header into a single trimmed line.
func unfoldSingleLine(lines []string) string {
	var parts []string
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, " ")
}

// unfoldMultiline unfolds a multiline Core Metadata header such as legacy
// Description or License, stripping the common continuation indentation
// (up to distutils' 8 spaces) while keeping relative indentation and blank
// lines intact.
func unfoldMultiline(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	first := strings.TrimSpace(lines[0])
	if len(lines) == 1 {
		return first
	}

	rest := lines[1:]
	const maxIndent = 8
	commonIndent := maxIndent
	hasNonBlank := false
	for _, line := range rest {
		if strings.TrimSpace(line) == "" {
			continue
		}
		hasNonBlank = true
		if line[0] == '\t' {
			commonIndent = 0
			break
		}
		spaces := 0
		for spaces < len(line) && spaces < maxIndent && line[spaces] == ' ' {
			spaces++
		}
		if spaces < commonIndent {
			commonIndent = spaces
		}
	}
	if !hasNonBlank {
		return first
	}

	unfolded := make([]string, 0, len(lines))
	if first != "" {
		unfolded = append(unfolded, first)
	}
	for _, line := range rest {
		if strings.TrimSpace(line) == "" {
			unfolded = append(unfolded, "")
			continue
		}
		if line[0] == '\t' {
			unfolded = append(unfolded, line[1:])
			continue
		}
		strip := 0
		for strip < commonIndent && strip < len(line) && line[strip] == ' ' {
			strip++
		}
		unfolded = append(unfolded, line[strip:])
	}
	return strings.Join(unfolded, "\n")
}

// parseCoreMetadataKeywords splits Core Metadata Keywords. Metadata 1.2+ uses
// commas (preserving multi-word keywords), while older 1.0/1.1 files use
// white space. Always returns a non-nil slice when the header is present.
func parseCoreMetadataKeywords(value string) []string {
	keywords := []string{}
	if strings.Contains(value, ",") {
		for item := range strings.SplitSeq(value, ",") {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				keywords = append(keywords, trimmed)
			}
		}
		return keywords
	}
	return append(keywords, strings.Fields(value)...)
}

// parseCoreMetadataProjectURL splits a Project-URL header of the form
// "Label, https://example.test". Entries without a comma or URL are skipped.
func parseCoreMetadataProjectURL(value string) (core.Link, bool) {
	label, rawURL, ok := strings.Cut(value, ",")
	if !ok {
		return core.Link{}, false
	}
	label = strings.TrimSpace(label)
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return core.Link{}, false
	}
	return core.Link{Label: label, URL: rawURL}, true
}

// coreMetadataDependencyScope derives the dependency scope from a PEP 508
// environment marker when every branch requires an extra (extra == "...").
// The marker itself is never evaluated or modified.
func coreMetadataDependencyScope(marker string) core.Scope {
	var exceeded bool
	extras, ok := markerRequiredExtras(marker, 0, &exceeded)
	if exceeded || !ok || len(extras) == 0 {
		return core.Runtime
	}
	scope := optionalGroupScope(extras[0])
	for _, extra := range extras[1:] {
		if optionalGroupScope(extra) != scope {
			return core.Optional
		}
	}
	return scope
}

func markerRequiredExtras(expr string, depth int, exceeded *bool) ([]string, bool) {
	// Limit rescans even when logical operators separate nested groups.
	if depth > 64 {
		*exceeded = true
		return nil, false
	}
	expr = stripOuterParens(strings.TrimSpace(expr))
	if expr == "" {
		return nil, false
	}

	if branches := splitMarkerLogical(expr, "or"); len(branches) > 1 {
		var extras []string
		for _, branch := range branches {
			branchExtras, ok := markerRequiredExtras(branch, depth+1, exceeded)
			if !ok {
				return nil, false
			}
			extras = append(extras, branchExtras...)
		}
		return extras, len(extras) > 0
	}

	if branches := splitMarkerLogical(expr, "and"); len(branches) > 1 {
		var extras []string
		for _, branch := range branches {
			branchExtras, ok := markerRequiredExtras(branch, depth+1, exceeded)
			if *exceeded {
				return nil, false
			}
			if ok {
				extras = append(extras, branchExtras...)
			}
		}
		return extras, len(extras) > 0
	}

	if extra, ok := parseMarkerExtraEquality(expr); ok {
		return []string{extra}, true
	}
	return nil, false
}

func stripOuterParens(expr string) string {
	// Bound rescans of nested markers from distribution metadata. An empty
	// expression leaves the dependency at its default runtime scope.
	const maxLayers = 64
	layers := 0
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		if layers == maxLayers {
			return ""
		}
		layers++
		depth := 0
		var quote byte
		enclosesAll := true
		for i := range len(expr) {
			c := expr[i]
			if quote != 0 {
				if c == quote {
					quote = 0
				}
				continue
			}
			switch c {
			case '\'', '"':
				quote = c
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 && i < len(expr)-1 {
					enclosesAll = false
				}
			}
			if !enclosesAll {
				break
			}
		}
		if !enclosesAll || depth != 0 {
			break
		}
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	return expr
}

// splitMarkerLogical splits a PEP 508 marker on a top-level "and" or "or"
// operator outside quotes and parentheses.
func splitMarkerLogical(expr, op string) []string {
	var parts []string
	depth := 0
	var quote byte
	start := 0
	opLen := len(op)

	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && i+opLen <= len(expr) && expr[i:i+opLen] == op &&
				isMarkerSeparatorBefore(expr, i) && isMarkerSeparatorAfter(expr, i+opLen) {
				parts = append(parts, strings.TrimSpace(expr[start:i]))
				start = i + opLen
				i += opLen - 1
			}
		}
	}
	if start == 0 {
		return nil
	}
	parts = append(parts, strings.TrimSpace(expr[start:]))
	return parts
}

func isMarkerSeparatorBefore(expr string, index int) bool {
	if index == 0 {
		return false
	}
	c := expr[index-1]
	return c == ' ' || c == '\t' || c == ')'
}

func isMarkerSeparatorAfter(expr string, index int) bool {
	if index >= len(expr) {
		return false
	}
	c := expr[index]
	return c == ' ' || c == '\t' || c == '('
}

func parseMarkerExtraEquality(expr string) (string, bool) {
	lhs, rhs, ok := strings.Cut(expr, "==")
	if !ok {
		return "", false
	}
	lhs = strings.TrimSpace(lhs)
	rhs = strings.TrimSpace(rhs)
	if lhs == "extra" {
		return unquoteMarkerString(rhs)
	}
	if rhs == "extra" {
		return unquoteMarkerString(lhs)
	}
	return "", false
}

func unquoteMarkerString(value string) (string, bool) {
	if len(value) < 2 {
		return "", false
	}
	quote := value[0]
	if (quote != '\'' && quote != '"') || value[len(value)-1] != quote {
		return "", false
	}
	inner := value[1 : len(value)-1]
	if strings.ContainsRune(inner, rune(quote)) {
		return "", false
	}
	return inner, true
}
