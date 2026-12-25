package pypi

import (
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

type setupToken struct {
	text    string
	quoted  bool
	dynamic bool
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
			word := source[start:i]
			if i < len(source) && (source[i] == '\'' || source[i] == '"') {
				prefix := strings.ToLower(word)
				switch prefix {
				case "u", "r", "b", "f", "br", "rb", "fr", "rf":
					value, next, ok := pythonStringLiteral(source, i)
					if !ok {
						return tokens, false
					}
					tokens = append(tokens, setupToken{text: value, quoted: true, dynamic: strings.ContainsAny(prefix, "fb")})
					i = next
					continue
				}
			}
			tokens = append(tokens, setupToken{text: word})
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

func isPackagingSetup(tokens []setupToken, i int) bool {
	if !tokens[i].is("setup") || !tokens[i+1].is("(") {
		return false
	}
	if i == 0 || !tokens[i-1].is(".") {
		return i == 0 || !tokens[i-1].is("def")
	}
	if i >= 2 && tokens[i-2].is("setuptools") {
		return i < 3 || !tokens[i-3].is(".")
	}
	return i >= 4 && tokens[i-2].is("core") && tokens[i-3].is(".") &&
		tokens[i-4].is("distutils") && (i < 5 || !tokens[i-5].is("."))
}

func setupDependencies(source string) ([]core.Dependency, core.ExtractionStatus, []core.Diagnostic) {
	tokens, lexed := setupTokens(source)
	var dependencies []core.Dependency
	var diagnostics []core.Diagnostic
	seen := make(map[core.Diagnostic]struct{})
	report := func(location, message string) {
		d := core.Diagnostic{Location: location, Message: message}
		if _, ok := seen[d]; ok {
			return
		}
		seen[d] = struct{}{}
		diagnostics = append(diagnostics, d)
	}
	readList := func(value []setupToken, location string, scope core.Scope) bool {
		if len(value) == 0 || !value[0].is("[") {
			report(location, "expected a literal list of requirements")
			return false
		}
		items, end := setupItems(value, 0)
		if end != len(value)-1 {
			report(location, "requirement list is followed by or contains an unresolved expression")
			// A concatenation can still contribute its literal prefix. Other
			// operations (e.g. slicing) may replace or discard those items.
			if end < 0 || !value[end+1].is("+") {
				return false
			}
		}
		// Validate the whole list before adding dependencies. A fallback
		// reads the entire field, including preceding literal items.
		values := make([]string, 0, len(items))
		for _, item := range items {
			var value strings.Builder
			literal := len(item) > 0
			for _, token := range item {
				if !token.quoted || token.dynamic {
					literal = false
					break
				}
				value.WriteString(token.text)
			}
			if !literal {
				report(location, "requirement is not a string literal")
				return false
			}
			values = append(values, value.String())
		}
		for _, value := range values {
			if requirement, ok := parsePEP508Requirement(value); ok {
				dependencies = append(dependencies, requirement.dependency(scope))
			} else {
				report(location, "could not parse requirement string")
			}
		}
		return true
	}
	found := false
	var computedArgs, readInstall, readExtras bool
	var fallbackInstall, fallbackExtras bool
	for i := 0; i+1 < len(tokens); i++ {
		if !isPackagingSetup(tokens, i) {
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
				computedArgs = true
				report("setup", "computed arguments may declare dependencies")
			case arg[0].is("install_requires") && arg[1].is("="):
				readInstall = true
				fallbackInstall = !readList(arg[2:], "install_requires", core.Runtime)
			case arg[1].is("=") && (arg[0].is("tests_require") || arg[0].is("setup_requires")):
				report(arg[0].text, "dependency field is not supported")
			case arg[0].is("extras_require") && arg[1].is("="):
				readExtras = true
				value := arg[2:]
				if len(value) == 0 || !value[0].is("{") {
					report("extras_require", "expected a literal mapping of requirement lists")
					fallbackExtras = true
					continue
				}
				groups, end := setupItems(value, 0)
				if end != len(value)-1 {
					report("extras_require", "could not read the entire extras mapping")
					fallbackExtras = true
					continue
				}
				extrasStart := len(dependencies)
				for _, group := range groups {
					if len(group) < 2 || !group[0].quoted || group[0].dynamic || !group[1].is(":") {
						report("extras_require", "extra name is not a string literal")
						continue
					}
					name := group[0].text
					if !readList(group[2:], "extras_require/"+name, optionalGroupScope(name)) {
						fallbackExtras = true
					}
				}
				if fallbackExtras {
					dependencies = dependencies[:extrasStart]
				}
			}
		}
		if end >= 0 {
			i = end
		}
	}
	if !found {
		report("setup", "could not find a recognized setup call")
		return setupKeywordDependencies(source, true, true), core.ExtractionPartial, diagnostics
	}
	if computedArgs || fallbackInstall || fallbackExtras {
		dependencies = append(dependencies, setupKeywordDependencies(source,
			fallbackInstall || computedArgs && !readInstall,
			fallbackExtras || computedArgs && !readExtras)...)
	}
	if !lexed && len(diagnostics) == 0 {
		report("setup", "could not scan the entire file")
	}
	if len(diagnostics) > 0 {
		return dependencies, core.ExtractionPartial, diagnostics
	}
	return dependencies, core.ExtractionComplete, nil
}

func setupKeywordDependencies(source string, install, extras bool) []core.Dependency {
	var deps []core.Dependency
	add := func(values []string, scope core.Scope) {
		for _, value := range values {
			if requirement, ok := parsePEP508Requirement(value); ok {
				deps = append(deps, requirement.dependency(scope))
			}
		}
	}
	if install {
		if start := setupKeywordValue(source, "install_requires", '['); start >= 0 {
			values, _ := pythonStringList(source, start)
			add(values, core.Runtime)
		}
	}
	if extras {
		if start := setupKeywordValue(source, "extras_require", '{'); start >= 0 {
			for _, group := range setupExtrasRequire(source, start) {
				add(group.requirements, optionalGroupScope(group.name))
			}
		}
	}
	return deps
}
