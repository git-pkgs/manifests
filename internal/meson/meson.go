// Package meson reads literal declarations in meson.build, without evaluating it.
package meson

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("meson", core.Manifest, parser{}, core.ExactMatch("meson.build"))
}

type parser struct{}

func (parser) Parse(_ string, content []byte) (*core.Result, error) {
	result := &core.Result{}
	locations := make(map[string]int)
	ts := tokenize(string(content))
	for i, t := range ts {
		if (t.text != "dependency" && t.text != "project") || (i > 0 && ts[i-1].text == ".") {
			continue
		}
		if i+1 >= len(ts) || ts[i+1].text != "(" || ts[i+1].span == 0 {
			continue
		}
		args := split(ts[i+2 : i+1+ts[i+1].span])
		if len(args) == 0 {
			continue
		}
		name := literal(args[0])
		if t.text == "project" {
			result.Name = name
			for _, arg := range args[1:] {
				key, value := keyword(arg)
				switch key {
				case "version":
					result.Version = literal(value)
				case "license":
					result.Licenses = licenses(value)
				}
			}
			continue
		}
		if name == "" {
			continue
		}
		scope := core.Runtime
		var version string
		for _, arg := range args[1:] {
			key, value := keyword(arg)
			// Additional positional names are alternative lookup names; report only the first.
			switch key {
			case "native":
				if len(value) == 1 && value[0].text == "true" {
					scope = core.Build
				}
			case "version":
				version = versionConstraint(value)
			}
		}
		result.Dependencies = append(result.Dependencies, core.Dependency{
			Name: name, Version: version, Scope: scope, Direct: true, DirectKnown: true, NoPURL: true,
		})
		result.Declarations = append(result.Declarations, core.Declaration{
			Name: name, Version: version, Scope: scope, Direct: true, NoPURL: true,
			Location: core.NextLocation(locations, "dependency/"+url.PathEscape(name)),
		})
	}
	return result, nil
}

func keyword(arg []token) (string, []token) {
	if len(arg) >= 3 && arg[1].text == ":" {
		return arg[0].text, arg[2:]
	}
	return "", nil
}

func licenses(value []token) []string {
	if s := literal(value); s != "" {
		return []string{s}
	}
	if len(value) < 2 || value[0].text != "[" || value[0].span != len(value)-1 {
		return nil
	}
	var out []string
	for _, item := range split(value[1 : len(value)-1]) {
		if s := literal(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// versionConstraint reports only fully literal strings or arrays of strings.
// Unlike licenses, a mixed array must not reduce to a partial constraint.
func versionConstraint(value []token) string {
	if len(value) < 2 || value[0].text != "[" || value[0].span != len(value)-1 {
		return literal(value)
	}
	var versions []string
	for _, item := range split(value[1 : len(value)-1]) {
		s := literal(item)
		if s == "" && (len(item) != 1 || (item[0].text != "''" && item[0].text != "''''''")) {
			return ""
		}
		versions = append(versions, s)
	}
	return strings.Join(versions, ", ")
}

// A literal must occupy the whole argument. In particular, f-strings,
// concatenations and method calls cannot have a literal prefix harvested.
func literal(arg []token) string {
	if len(arg) != 1 {
		return ""
	}
	s := arg[0].text
	if len(s) < 2 || s[0] != '\'' || s[len(s)-1] != '\'' {
		return ""
	}
	if strings.HasPrefix(s, "'''") {
		if len(s) < 6 {
			return ""
		}
		return s[3 : len(s)-3] // Meson multiline strings are raw.
	}
	s = s[1 : len(s)-1]
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for len(s) > 0 {
		r, _, tail, err := strconv.UnquoteChar(s, '\'')
		if err != nil {
			return "" // Unsupported escape: don't guess the value.
		}
		out.WriteRune(r)
		s = tail
	}
	return out.String()
}

// span is the distance from a matched opening delimiter to its closing one.
// This lets split skip nested calls, arrays and dictionaries in one step.
type token struct {
	text string
	span int
}

func split(tokens []token) [][]token {
	var args [][]token
	start := 0
	for i := 0; i < len(tokens); i++ {
		if tokens[i].text == "," {
			args = append(args, tokens[start:i])
			start = i + 1
		} else {
			i += tokens[i].span
		}
	}
	if start < len(tokens) {
		args = append(args, tokens[start:])
	}
	return args
}

func tokenize(src string) []token {
	var ts []token
	var stack []int
	for i := 0; i < len(src); {
		start := i
		c := src[i]
		i++
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' && len(stack) > 0:
			continue
		case c == '\\':
			// Meson allows horizontal space and a comment before the continued newline.
			j := i
			for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < len(src) && src[j] == '#' {
				for j < len(src) && src[j] != '\n' {
					j++
				}
			}
			if j < len(src) && src[j] == '\r' {
				j++
			}
			if j < len(src) && src[j] == '\n' {
				i = j + 1
				continue
			}
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		case c == '\'':
			if strings.HasPrefix(src[start:], "'''") {
				end := strings.Index(src[start+3:], "'''")
				if end < 0 {
					return ts
				}
				i = start + 6 + end
			} else {
				for i < len(src) && src[i] != '\'' {
					if src[i] == '\\' && i+1 < len(src) {
						i++
					}
					i++
				}
				if i == len(src) {
					return ts
				}
				i++
			}
		case word(c):
			for i < len(src) && word(src[i]) {
				i++
			}
		case c == '(' || c == '[' || c == '{':
			stack = append(stack, len(ts))
		case c == ')' || c == ']' || c == '}':
			if len(stack) > 0 {
				open := stack[len(stack)-1]
				if closing(ts[open].text[0]) == c {
					ts[open].span = len(ts) - open
					stack = stack[:len(stack)-1]
				}
			}
		}
		ts = append(ts, token{text: src[start:i]})
	}
	return ts
}

func word(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}

func closing(c byte) byte {
	switch c {
	case '(':
		return ')'
	case '[':
		return ']'
	default:
		return '}'
	}
}
