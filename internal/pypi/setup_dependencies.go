package pypi

import (
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

type setupToken struct {
	text   string
	quoted bool
}

// setupTokens recognizes just enough Python syntax to visit literal dependency
// declarations without interpreting or evaluating expressions.
func setupTokens(source string) ([]setupToken, bool) {
	var tokens []setupToken
	for i := 0; i < len(source); {
		c := source[i]
		switch {
		case strings.ContainsRune(" \t\r\n\f", rune(c)):
			i++
		case c == '#':
			n := strings.IndexByte(source[i:], '\n')
			if n < 0 {
				return tokens, true
			}
			i += n + 1
		case c == '\'' || c == '"':
			value, next, ok := pythonStringLiteral(source, i)
			if !ok {
				return tokens, false
			}
			tokens = append(tokens, setupToken{text: value, quoted: true})
			i = next
		case isSetupWord(c):
			start := i
			for i < len(source) && isSetupWord(source[i]) {
				i++
			}
			tokens = append(tokens, setupToken{text: source[start:i]})
		default:
			tokens = append(tokens, setupToken{text: source[i : i+1]})
			i++
		}
	}
	return tokens, true
}

func isSetupWord(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 128
}

func (t setupToken) is(s string) bool { return !t.quoted && t.text == s }

// setupItems splits only at commas at this container's immediate depth. It
// returns the closing token's index, or -1 for an unterminated container.
func setupItems(tokens []setupToken, opener int) ([][]setupToken, int) {
	closing := map[string]string{"(": ")", "[": "]", "{": "}"}
	stack := []string{closing[tokens[opener].text]}
	start := opener + 1
	var parts [][]setupToken
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.quoted {
			continue
		}
		if end := closing[t.text]; end != "" {
			stack = append(stack, end)
		} else if t.is(")") || t.is("]") || t.is("}") {
			if t.text != stack[len(stack)-1] {
				break
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				if i > start {
					parts = append(parts, tokens[start:i])
				}
				return parts, i
			}
		} else if t.is(",") && len(stack) == 1 {
			parts = append(parts, tokens[start:i])
			start = i + 1
		}
	}
	return parts, -1
}

func setupDependencies(source string) ([]core.Dependency, core.ExtractionStatus, []core.Diagnostic) {
	tokens, lexed := setupTokens(source)
	var dependencies []core.Dependency
	var diagnostics []core.Diagnostic
	report := func(location, message string) {
		diagnostics = append(diagnostics, core.Diagnostic{Location: location, Message: message})
	}
	readList := func(value []setupToken, location string, scope core.Scope) {
		if len(value) == 0 || !value[0].is("[") {
			report(location, "expected a literal list of requirements")
			return
		}
		items, end := setupItems(value, 0)
		if end != len(value)-1 {
			report(location, "requirement list is followed by or contains an unresolved expression")
			// A concatenation can still contribute its literal prefix. Other
			// operations (e.g. slicing) may replace or discard those items.
			if end >= 0 && !value[end+1].is("+") {
				return
			}
		}
		for _, item := range items {
			if len(item) != 1 || !item[0].quoted {
				report(location, "requirement is not a string literal")
				continue
			}
			if requirement, ok := parsePEP508Requirement(item[0].text); ok {
				dependencies = append(dependencies, requirement.dependency(scope))
			} else {
				report(location, "could not parse requirement string")
			}
		}
	}
	found := false
	for i := 0; i+1 < len(tokens); i++ {
		if !tokens[i].is("setup") || !tokens[i+1].is("(") || i > 0 && tokens[i-1].is("def") {
			continue
		}
		if found {
			report("setup", "multiple setup calls prevent determining the effective dependencies")
			break
		}
		found = true
		args, end := setupItems(tokens, i+1)
		if end < 0 {
			report("setup", "could not read the entire setup call")
		}
		for _, arg := range args {
			if len(arg) < 2 {
				continue
			}
			switch {
			case arg[0].is("*"):
				report("setup", "computed arguments may declare dependencies")
			case arg[0].is("install_requires") && arg[1].is("="):
				readList(arg[2:], "install_requires", core.Runtime)
				// Preserve the existing same-name assignment fallback without
				// treating its result as proof of complete extraction.
				if len(arg) == 3 && arg[2].is("install_requires") {
					if start := setupKeywordValue(source, "install_requires", '['); start >= 0 {
						values, _ := pythonStringList(source, start)
						for _, value := range values {
							if requirement, ok := parsePEP508Requirement(value); ok {
								dependencies = append(dependencies, requirement.dependency(core.Runtime))
							}
						}
					}
				}
			case arg[0].is("extras_require") && arg[1].is("="):
				value := arg[2:]
				if len(value) == 0 || !value[0].is("{") {
					report("extras_require", "expected a literal mapping of requirement lists")
					// Keep the same-name fallback, without claiming that the
					// dynamically supplied mapping was resolved completely.
					if len(value) == 1 && value[0].is("extras_require") {
						if start := setupKeywordValue(source, "extras_require", '{'); start >= 0 {
							for _, group := range setupExtrasRequire(source, start) {
								scope := optionalGroupScope(group.name)
								for _, text := range group.requirements {
									if requirement, ok := parsePEP508Requirement(text); ok {
										dependencies = append(dependencies, requirement.dependency(scope))
									}
								}
							}
						}
					}
					continue
				}
				groups, end := setupItems(value, 0)
				if end != len(value)-1 {
					report("extras_require", "could not read the entire extras mapping")
				}
				for _, group := range groups {
					if len(group) < 2 || !group[0].quoted || !group[1].is(":") {
						report("extras_require", "extra name is not a string literal")
						continue
					}
					name := group[0].text
					readList(group[2:], "extras_require/"+name, optionalGroupScope(name))
				}
			}
		}
		if end >= 0 {
			i = end
		}
	}
	if !found {
		// Retain the old best-effort output for aliases and other source the
		// scanner cannot identify as a setup call, without claiming completeness.
		return legacySetupDependencies(source), core.ExtractionUnspecified, nil
	}
	if !lexed && len(diagnostics) == 0 {
		report("setup", "could not scan the entire file")
	}
	if len(diagnostics) > 0 {
		return dependencies, core.ExtractionPartial, diagnostics
	}
	return dependencies, core.ExtractionComplete, nil
}

// legacySetupDependencies preserves extraction behavior when the setup call
// itself could not be recognized by the status-aware scanner.
func legacySetupDependencies(source string) []core.Dependency {
	var deps []core.Dependency
	add := func(values []string, scope core.Scope) {
		for _, value := range values {
			if requirement, ok := parsePEP508Requirement(value); ok {
				deps = append(deps, requirement.dependency(scope))
			}
		}
	}
	if start := setupKeywordValue(source, "install_requires", '['); start >= 0 {
		values, _ := pythonStringList(source, start)
		add(values, core.Runtime)
	}
	if start := setupKeywordValue(source, "extras_require", '{'); start >= 0 {
		for _, group := range setupExtrasRequire(source, start) {
			add(group.requirements, optionalGroupScope(group.name))
		}
	}
	return deps
}
