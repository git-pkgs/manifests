package nix

import "strings"

// nixBinding is one literal string assignment found in the root attribute set
// of a Nix file. path is the dotted attribute path with nested attribute sets
// flattened, so `inputs = { a.url = "x"; }` gives the path inputs, a, url.
type nixBinding struct {
	path  []string
	value string
}

type nixToken struct {
	kind  byte // 'i' identifier, 's' literal string, 'x' non-literal string, otherwise the punctuation byte
	value string
}

// parseNixBindings reads the bindings of the root attribute set that assign a
// plain string. Anything else, such as expressions, interpolated strings,
// lists and function bodies, is skipped. It never fails: malformed input
// yields the bindings found before the problem.
func parseNixBindings(content []byte) []nixBinding {
	tokens := tokenizeNix(content)
	position := 0
	for position < len(tokens) {
		token := tokens[position]
		switch {
		case token.kind == 'i' && token.value == "let":
			position = skipNixLet(tokens, position)
		case token.kind == '{':
			var bindings []nixBinding
			parseNixAttrSet(tokens, position+1, nil, &bindings)
			return bindings
		default:
			position++
		}
	}
	return nil
}

// skipNixLet returns the position after the "in" that closes the let at start.
func skipNixLet(tokens []nixToken, start int) int {
	depth := 0
	for position := start; position < len(tokens); position++ {
		if tokens[position].kind != 'i' {
			continue
		}
		switch tokens[position].value {
		case "let":
			depth++
		case "in":
			depth--
			if depth == 0 {
				return position + 1
			}
		}
	}
	return len(tokens)
}

// parseNixAttrSet reads bindings until the closing brace and returns the
// position after it.
func parseNixAttrSet(tokens []nixToken, position int, prefix []string, bindings *[]nixBinding) int {
	for position < len(tokens) {
		token := tokens[position]
		if token.kind == '}' {
			return position + 1
		}
		if token.kind == ';' {
			position++
			continue
		}
		if token.kind == 'i' && token.value == "inherit" {
			position = skipNixValue(tokens, position)
			continue
		}
		path, next := parseNixAttrPath(tokens, position)
		if len(path) == 0 || next >= len(tokens) || tokens[next].kind != '=' {
			position = skipNixValue(tokens, position)
			continue
		}
		full := append(append([]string(nil), prefix...), path...)
		position = next + 1
		if position >= len(tokens) {
			return position
		}
		switch value := tokens[position]; {
		case value.kind == '{':
			position = parseNixAttrSet(tokens, position+1, full, bindings)
		case value.kind == 's' && position+1 < len(tokens) && tokens[position+1].kind == ';':
			*bindings = append(*bindings, nixBinding{path: full, value: value.value})
			position += 2
		default:
			position = skipNixValue(tokens, position)
		}
	}
	return position
}

// parseNixAttrPath reads name or name.name... where each part is an
// identifier or a quoted string.
func parseNixAttrPath(tokens []nixToken, position int) ([]string, int) {
	var path []string
	for position < len(tokens) {
		token := tokens[position]
		if token.kind != 'i' && token.kind != 's' {
			return nil, position
		}
		path = append(path, token.value)
		position++
		if position < len(tokens) && tokens[position].kind == '.' {
			position++
			continue
		}
		break
	}
	return path, position
}

// skipNixValue advances past the next semicolon that is not nested inside
// braces, brackets or parentheses, or stops before a closing brace that ends
// the surrounding attribute set.
func skipNixValue(tokens []nixToken, position int) int {
	depth := 0
	for position < len(tokens) {
		switch tokens[position].kind {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth == 0 {
				return position
			}
			depth--
		case ';':
			if depth == 0 {
				return position + 1
			}
		}
		position++
	}
	return position
}

// tokenizeNix splits Nix source into the tokens the reader above needs.
// Comments are dropped. A string with interpolation, and an indented string,
// is a non-literal token so its value is never trusted.
func tokenizeNix(content []byte) []nixToken {
	var tokens []nixToken
	for position := 0; position < len(content); {
		character := content[position]
		switch {
		case character == ' ' || character == '\t' || character == '\r' || character == '\n':
			position++
		case character == '#':
			for position < len(content) && content[position] != '\n' {
				position++
			}
		case character == '/' && position+1 < len(content) && content[position+1] == '*':
			end := strings.Index(string(content[position+2:]), "*/")
			if end < 0 {
				return tokens
			}
			position += end + 4
		case character == '"':
			token, next := readNixString(content, position)
			tokens = append(tokens, token)
			position = next
		case character == '\'' && position+1 < len(content) && content[position+1] == '\'':
			position += 2
			for position < len(content) {
				if content[position] == '\'' && position+1 < len(content) && content[position+1] == '\'' {
					if position+2 < len(content) && content[position+2] == '\'' {
						position += 3 // escaped quotes: '''
						continue
					}
					position += 2
					break
				}
				position++
			}
			tokens = append(tokens, nixToken{kind: 'x'})
		case isNixIdentifierByte(character):
			start := position
			for position < len(content) && isNixIdentifierByte(content[position]) {
				position++
			}
			tokens = append(tokens, nixToken{kind: 'i', value: string(content[start:position])})
		default:
			tokens = append(tokens, nixToken{kind: character})
			position++
		}
	}
	return tokens
}

func readNixString(content []byte, position int) (nixToken, int) {
	position++
	var value strings.Builder
	literal := true
	for position < len(content) {
		character := content[position]
		switch {
		case character == '"':
			if !literal {
				return nixToken{kind: 'x'}, position + 1
			}
			return nixToken{kind: 's', value: value.String()}, position + 1
		case character == '\\' && position+1 < len(content):
			value.WriteByte(content[position+1])
			position += 2
		case character == '$' && position+1 < len(content) && content[position+1] == '{':
			literal = false
			position += 2
			for depth := 1; position < len(content) && depth > 0; position++ {
				switch content[position] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
		default:
			value.WriteByte(character)
			position++
		}
	}
	return nixToken{kind: 'x'}, position
}

func isNixIdentifierByte(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' || character == '_' || character == '-' || character == '\''
}
