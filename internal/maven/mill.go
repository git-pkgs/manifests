package maven

import (
	"regexp"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("maven", core.Manifest, &millParser{}, core.ExactMatch("build.mill", "build.sc"))
}

// millParser reads the ivy"..." and mvn"..." dependency literals of a Mill
// build.mill or build.sc.
type millParser struct{}

var (
	// group, ":" (plain), "::" (Scala) or ":::" (full Scala version), artifact,
	// then an optional ":" or "::" (platform) and the version.
	millSpecRegex = regexp.MustCompile(`^([^:\s]+):{1,3}([^:\s]+)(?:::?(.*))?$`)
	// $name and ${name} inside a literal.
	millVarRegex = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// millLiteral is one ivy"..." or mvn"..." literal, with the def it appears in
// and whether that is inside a test module.
type millLiteral struct {
	spec string
	def  string
	test bool
}

func (p *millParser) Parse(filename string, content []byte) (*core.Result, error) {
	literals, vals := scanMill(string(content))

	var deps []core.Dependency
	seen := make(map[string]bool)
	for _, literal := range literals {
		scope, ok := millScope(literal.def, literal.test)
		if !ok {
			continue
		}
		spec, _, _ := strings.Cut(resolveMillVars(literal.spec, vals), ";")
		m := millSpecRegex.FindStringSubmatch(strings.TrimSpace(spec))
		if m == nil || strings.Contains(m[1]+m[2], "$") {
			continue
		}
		version := strings.TrimSpace(m[3])
		if strings.Contains(version, "$") {
			version = ""
		}
		name := m[1] + ":" + m[2]
		key := name + "\x00" + version + "\x00" + string(scope)
		if seen[key] {
			continue
		}
		seen[key] = true
		deps = append(deps, core.Dependency{Name: name, Version: version, Scope: scope, Direct: true, DirectKnown: true})
	}
	return &core.Result{Dependencies: deps}, nil
}

// millIgnoredDefs hold version pins, BOM entries or the project's own earlier
// releases, not dependencies.
var millIgnoredDefs = map[string]bool{
	"bomMvnDeps":            true,
	"bomIvyDeps":            true,
	"depManagement":         true,
	"mimaPreviousArtifacts": true,
}

// millScope maps the def a literal sits in to a scope, and reports false for defs that hold no dependencies.
func millScope(def string, test bool) (core.Scope, bool) {
	lower := strings.ToLower(def)
	switch {
	case millIgnoredDefs[def]:
		return "", false
	case strings.Contains(lower, "plugin"):
		return core.Build, true
	case test:
		return core.Test, true
	case strings.HasPrefix(lower, "compile"):
		return core.Optional, true
	}
	return core.Runtime, true
}

// millVal is the value of a name defined as a plain string. A name with a
// definition that is not a plain string, or with two different values, is not known.
type millVal struct {
	value string
	known bool
}

// defineMillVal records a definition of name. value is "" with plain false for a
// definition that is a call, an expression or a var.
func defineMillVal(vals map[string]millVal, name, value string, plain bool) {
	prev, seen := vals[name]
	if !plain || seen && (!prev.known || prev.value != value) {
		vals[name] = millVal{}
		return
	}
	vals[name] = millVal{value: value, known: true}
}

// resolveMillVars replaces $name and ${name} with the value of a name whose
// definitions are all the same plain string, and leaves any other interpolation in place.
func resolveMillVars(spec string, vals map[string]millVal) string {
	return millVarRegex.ReplaceAllStringFunc(spec, func(match string) string {
		m := millVarRegex.FindStringSubmatch(match)
		name := m[1]
		if name == "" {
			name = m[2]
		}
		if v := vals[name]; v.known {
			return v.value
		}
		return match
	})
}

// scanMill returns the dependency literals of a Mill build file and its plain string vals.
func scanMill(text string) ([]millLiteral, map[string]millVal) {
	var literals []millLiteral
	vals := make(map[string]millVal)
	var testStack []bool // one entry per open brace: inside a test module
	var header strings.Builder
	capturing := false // between object, class or trait and its opening brace
	parens := 0
	def := ""
	defDepth := 0      // brace depth the current def was declared at
	defOpened := false // a brace has opened inside the current def

	inTest := func() bool { return len(testStack) > 0 && testStack[len(testStack)-1] }

	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case strings.HasPrefix(text[i:], "//"):
			i = skipMillLine(text, i)
		case strings.HasPrefix(text[i:], "/*"):
			i = skipMillBlockComment(text, i)
		case c == '"':
			i = skipMillString(text, i)
		case c == '\'':
			i = skipMillChar(text, i)
		case c == '`':
			i = skipMillBackticks(text, i)
		case isMillIdentStart(c):
			j := i
			for j < len(text) && isMillIdentPart(text[j]) {
				j++
			}
			word := text[i:j]
			if j < len(text) && text[j] == '"' {
				body, end := readMillInterpolated(text, j)
				if word == "ivy" || word == "mvn" {
					literals = append(literals, millLiteral{spec: body, def: def, test: inTest()})
				}
				i = end
				continue
			}
			switch {
			case word == "object" || word == "class" || word == "trait":
				capturing, parens = true, 0
				header.Reset()
				if len(testStack) <= defDepth {
					def = ""
				}
			case (word == "def" || word == "val" || word == "var") && (!capturing || parens == 0):
				capturing = false
				if def == "" || len(testStack) <= defDepth {
					def = ""
					if word == "def" {
						def, defDepth, defOpened = millNextIdent(text, j), len(testStack), false
					}
				}
				if name := millNextIdent(text, j); name != "" {
					value, plain := "", false
					if word == "val" || word == "def" && !millHasParams(text, j) {
						_, value, plain = millStringVal(text, j)
					}
					defineMillVal(vals, name, value, plain)
				}
			case capturing:
				header.WriteString(word)
				header.WriteByte(' ')
			}
			i = j
		case c == '{':
			test := inTest()
			if capturing {
				test = test || millTestHeader(header.String())
				capturing = false
			}
			testStack = append(testStack, test)
			if def != "" && len(testStack) > defDepth {
				defOpened = true
			}
			i++
		case c == '}':
			if len(testStack) > 0 {
				testStack = testStack[:len(testStack)-1]
			}
			if def != "" && (len(testStack) < defDepth || defOpened && len(testStack) == defDepth) {
				def, defOpened = "", false
			}
			i++
		case c == '(' && capturing:
			parens++
			i++
		case c == ')' && capturing && parens > 0:
			parens--
			i++
		default:
			i++
		}
	}
	return literals, vals
}

// millTestHeader reports whether the header of an object, class or trait names
// a Mill test module: ScalaTests, JavaTests, TestModule.Utest, FooTestModule.
func millTestHeader(header string) bool {
	for _, word := range strings.Fields(header) {
		if strings.HasSuffix(word, "Tests") || strings.HasSuffix(word, "TestModule") || word == "Tests" {
			return true
		}
	}
	return false
}

func isMillIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isMillIdentPart(c byte) bool {
	return isMillIdentStart(c) || c >= '0' && c <= '9'
}

func skipMillLine(text string, i int) int {
	if end := strings.IndexByte(text[i:], '\n'); end >= 0 {
		return i + end
	}
	return len(text)
}

// skipMillBlockComment returns the index after the block comment that starts at
// i. Scala block comments nest.
func skipMillBlockComment(text string, i int) int {
	depth := 0
	for j := i; j+1 < len(text); {
		switch {
		case text[j] == '/' && text[j+1] == '*':
			depth++
			j += 2
		case text[j] == '*' && text[j+1] == '/':
			depth--
			j += 2
			if depth == 0 {
				return j
			}
		default:
			j++
		}
	}
	return len(text)
}

// skipMillString returns the index after the plain or triple-quoted string
// that starts at i. A plain string ends at a newline if it is not closed.
func skipMillString(text string, i int) int {
	if strings.HasPrefix(text[i:], `"""`) {
		if end := strings.Index(text[i+3:], `"""`); end >= 0 {
			return i + 3 + end + 3
		}
		return len(text)
	}
	for j := i + 1; j < len(text); j++ {
		switch text[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		case '\n':
			return j
		}
	}
	return len(text)
}

// skipMillChar skips a character literal such as '{' or '\n'. A quote that
// starts no character literal, as in a symbol, is skipped alone.
func skipMillChar(text string, i int) int {
	switch {
	case i+2 < len(text) && text[i+1] != '\\' && text[i+2] == '\'':
		return i + 3
	case i+1 < len(text) && text[i+1] == '\\':
		if end := strings.IndexByte(text[i+2:], '\''); end >= 0 && end < 8 {
			return i + 2 + end + 1
		}
	}
	return i + 1
}

func skipMillBackticks(text string, i int) int {
	if end := strings.IndexByte(text[i+1:], '`'); end >= 0 {
		return i + 1 + end + 1
	}
	return len(text)
}

// skipMillInterpolation returns the index after the } that closes the { at i,
// stepping over strings, character literals and comments that hold braces.
func skipMillInterpolation(text string, i int) int {
	depth := 0
	for j := i; j < len(text); {
		switch text[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j + 1
			}
		case '"':
			j = skipMillString(text, j)
			continue
		case '\'':
			j = skipMillChar(text, j)
			continue
		case '/':
			switch {
			case strings.HasPrefix(text[j:], "//"):
				j = skipMillLine(text, j)
				continue
			case strings.HasPrefix(text[j:], "/*"):
				j = skipMillBlockComment(text, j)
				continue
			}
		}
		j++
	}
	return len(text)
}

// readMillInterpolated reads the interpolated string whose opening quote is at
// start, and returns what is between the quotes and the index after them.
func readMillInterpolated(text string, start int) (string, int) {
	triple := strings.HasPrefix(text[start:], `"""`)
	i := start + 1
	if triple {
		i = start + 3
	}
	bodyStart := i
	for i < len(text) {
		switch {
		case text[i] == '\\' && !triple:
			i += 2
		case text[i] == '$' && i+1 < len(text) && text[i+1] == '{':
			i = skipMillInterpolation(text, i+1)
		case text[i] == '$' && i+1 < len(text) && text[i+1] == '$':
			i += 2
		case triple && strings.HasPrefix(text[i:], `"""`):
			return text[bodyStart:i], i + 3
		case !triple && text[i] == '"':
			return text[bodyStart:i], i + 1
		case !triple && text[i] == '\n':
			return text[bodyStart:i], i
		default:
			i++
		}
	}
	if bodyStart > len(text) {
		return "", len(text)
	}
	return text[bodyStart:], len(text)
}

// millHasParams reports whether the def name that follows the keyword ending at
// i takes parameters, so its right-hand side is not a constant.
func millHasParams(text string, i int) bool {
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	for i < len(text) && isMillIdentPart(text[i]) {
		i++
	}
	return i < len(text) && (text[i] == '(' || text[i] == '[')
}

// millNextIdent returns the identifier that follows the keyword ending at i.
func millNextIdent(text string, i int) string {
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	j := i
	for j < len(text) && isMillIdentPart(text[j]) {
		j++
	}
	return text[i:j]
}

// millStringVal reads `name = "value"` or `name: String = "value"` after a val
// keyword ending at i. It only accepts a plain string that is the whole right
// hand side, so `"a" + b` is not taken for "a".
func millStringVal(text string, i int) (string, string, bool) {
	name := millNextIdent(text, i)
	if name == "" {
		return "", "", false
	}
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	i += len(name)
	for i < len(text) && text[i] != '=' && text[i] != '\n' && text[i] != ';' && text[i] != '{' {
		i++
	}
	if i >= len(text) || text[i] != '=' {
		return "", "", false
	}
	i++
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	if i >= len(text) || text[i] != '"' || strings.HasPrefix(text[i:], `"""`) {
		return "", "", false
	}
	end := skipMillString(text, i)
	if end > len(text) || end-i < 2 || text[end-1] != '"' {
		return "", "", false
	}
	value := text[i+1 : end-1]
	if strings.Contains(value, `\`) {
		return "", "", false
	}
	for end < len(text) {
		switch {
		case text[end] == ' ' || text[end] == '\t':
			end++
		case strings.HasPrefix(text[end:], "/*"):
			end = skipMillBlockComment(text, end)
		default:
			if !strings.ContainsRune("\r\n;})", rune(text[end])) && !strings.HasPrefix(text[end:], "//") {
				return "", "", false
			}
			return name, value, true
		}
	}
	return name, value, true
}
