package meson

import (
	"fmt"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("meson", core.Manifest, &manifestParser{}, core.ExactMatch("meson.build"))
}

type manifestParser struct{}

// Parse inspects literal declarations only, without running Meson, reading
// adjacent files, or trying to resolve control flow, variables or expressions.
func (*manifestParser) Parse(filename string, content []byte) (*core.Result, error) {
	tokens, err := tokenize(content)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	result := &core.Result{}
	for i, tok := range tokens {
		if tok.kind != 'i' || (tok.value != "project" && tok.value != "dependency") ||
			i+1 >= len(tokens) || tokens[i+1].kind != '(' || (i > 0 && tokens[i-1].kind == '.') {
			continue
		}
		args := arguments(tokens, i+1)
		if len(args) == 0 {
			continue
		}
		name, ok := literal(args[0])
		if tok.value == "dependency" {
			if ok && name != "" {
				scope := core.Runtime
				for _, arg := range args[1:] {
					if len(arg) == 3 && arg[0].kind == 'i' && arg[0].value == "native" &&
						arg[1].kind == ':' && arg[2].kind == 'i' && arg[2].value == "true" {
						scope = core.Build
					}
				}
				result.Dependencies = append(result.Dependencies, core.Dependency{
					Name: name, Scope: scope, Direct: true, DirectKnown: true, NoPURL: true,
				})
			}
			continue
		}
		if ok {
			result.Name = name
		}
		for _, arg := range args[1:] {
			if len(arg) < 3 || arg[0].kind != 'i' || arg[1].kind != ':' {
				continue
			}
			switch arg[0].value {
			case "version":
				if value, ok := literal(arg[2:]); ok {
					result.Version = value
				}
			case "license":
				if values, ok := stringList(arg[2:]); ok {
					result.Licenses = values
				}
			}
		}
	}
	return result, nil
}

func literal(tokens []token) (string, bool) {
	if len(tokens) == 1 && tokens[0].kind == 's' {
		return tokens[0].value, true
	}
	return "", false
}

func stringList(tokens []token) ([]string, bool) {
	if value, ok := literal(tokens); ok {
		return []string{value}, true
	}
	if len(tokens) < 2 || tokens[0].kind != '[' || tokens[len(tokens)-1].kind != ']' {
		return nil, false
	}
	var values []string
	for i := 1; i < len(tokens)-1; {
		if tokens[i].kind != 's' {
			return nil, false
		}
		values = append(values, tokens[i].value)
		i++
		if i == len(tokens)-1 {
			break
		}
		if tokens[i].kind != ',' {
			return nil, false
		}
		i++
	}
	return values, true
}

// arguments splits a call at commas, jumping over nested delimiter pairs.
func arguments(tokens []token, open int) [][]token {
	close := tokens[open].end
	var args [][]token
	start := open + 1
	for i := start; i < close; i++ {
		switch tokens[i].kind {
		case '(', '[', '{':
			i = tokens[i].end
		case ',':
			args = append(args, tokens[start:i])
			start = i + 1
		}
	}
	if start < close {
		args = append(args, tokens[start:close])
	}
	return args
}

type token struct {
	kind  byte
	value string
	end   int
}

// tokenize treats quoted strings and comments as opaque so they cannot
// introduce fake calls. Escaped and multiline strings are conservatively
// non-literal; the parser does not interpret their contents.
func tokenize(content []byte) ([]token, error) {
	var tokens []token
	var stack []int
	for i := 0; i < len(content); {
		c := content[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '#':
			for i < len(content) && content[i] != '\n' {
				i++
			}
		case c == '\'':
			start := i
			triple := i+2 < len(content) && content[i+1] == '\'' && content[i+2] == '\''
			width := 1
			if triple {
				width = 3
			}
			i += width
			valueStart := i
			escaped := triple
			closed := false
			for i < len(content) {
				if content[i] == '\\' {
					escaped = true
					i += 2
					continue
				}
				if content[i] == '\'' && (!triple || (i+2 < len(content) && content[i+1] == '\'' && content[i+2] == '\'')) {
					kind := byte('s')
					if escaped {
						kind = 'x'
					}
					tokens = append(tokens, token{kind: kind, value: string(content[valueStart:i])})
					i += width
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string at byte %d", start)
			}
		case isIdentStart(c):
			start := i
			i++
			for i < len(content) && (isIdentStart(content[i]) || (content[i] >= '0' && content[i] <= '9')) {
				i++
			}
			tokens = append(tokens, token{kind: 'i', value: string(content[start:i])})
		case c == '(' || c == '[' || c == '{':
			stack = append(stack, len(tokens))
			tokens = append(tokens, token{kind: c})
			i++
		case c == ')' || c == ']' || c == '}':
			if len(stack) == 0 {
				return nil, fmt.Errorf("unexpected closing delimiter at byte %d", i)
			}
			top := stack[len(stack)-1]
			if !matching(tokens[top].kind, c) {
				return nil, fmt.Errorf("mismatched delimiter at byte %d", i)
			}
			stack = stack[:len(stack)-1]
			tokens[top].end = len(tokens)
			tokens = append(tokens, token{kind: c})
			i++
		default:
			tokens = append(tokens, token{kind: c})
			i++
		}
	}
	if len(stack) != 0 {
		return nil, fmt.Errorf("unclosed delimiter")
	}
	return tokens, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func matching(a, b byte) bool {
	return a == '(' && b == ')' || a == '[' && b == ']' || a == '{' && b == '}'
}
