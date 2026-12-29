package terraform

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxHCLDepth bounds block and expression nesting.
const maxHCLDepth = 64

type hclTokenKind int

const (
	hclWord hclTokenKind = iota
	hclString
	hclPunct
	hclNewline
)

type hclToken struct {
	kind hclTokenKind
	text string
}

// hclBody holds the literal attributes and nested blocks of an HCL body.
// Values that are not string literals or lists of them are recorded as non-literal.
type hclBody struct {
	attrs  map[string]hclValue
	blocks []hclBlock
}

type hclBlock struct {
	kind   string
	labels []string
	body   *hclBody
}

type hclValue struct {
	literal bool
	str     *string
	list    []string
}

func (b *hclBody) stringAttr(name string) (string, bool) {
	value, ok := b.attrs[name]
	if !ok || !value.literal || value.str == nil {
		return "", false
	}
	return *value.str, true
}

func (b *hclBody) listAttr(name string) []string {
	value, ok := b.attrs[name]
	if !ok || !value.literal || value.str != nil {
		return nil
	}
	return value.list
}

// parseHCL reads HCL native syntax structurally, without evaluating expressions.
// Templates and heredocs are rejected because they cannot be read without evaluation.
func parseHCL(content []byte) (*hclBody, error) {
	tokens, err := tokenizeHCL(string(content))
	if err != nil {
		return nil, err
	}
	p := &hclParser{tokens: tokens}
	body, err := p.body(0)
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.tokens) {
		return nil, fmt.Errorf("unexpected %q", p.tokens[p.pos].text)
	}
	return body, nil
}

func tokenizeHCL(src string) ([]hclToken, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	var tokens []hclToken
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '\n':
			tokens = append(tokens, hclToken{kind: hclNewline, text: "\n"})
			i++
		case c == '#' || strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, errors.New("unterminated comment")
			}
			i += end + 4
		case strings.HasPrefix(src[i:], "<<"):
			return nil, errors.New("heredoc strings are not supported")
		case c == '"':
			text, n, err := readHCLString(src[i:])
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, hclToken{kind: hclString, text: text})
			i += n
		case isHCLWordByte(c):
			start := i
			for i < len(src) && isHCLWordByte(src[i]) {
				i++
			}
			tokens = append(tokens, hclToken{kind: hclWord, text: src[start:i]})
		default:
			_, size := utf8.DecodeRuneInString(src[i:])
			tokens = append(tokens, hclToken{kind: hclPunct, text: src[i : i+size]})
			i += size
		}
	}
	return tokens, nil
}

func isHCLWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}

// readHCLString reads a quoted string at the start of src, returning its value and length.
func readHCLString(src string) (string, int, error) {
	var out strings.Builder
	for i := 1; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '"':
			return out.String(), i + 1, nil
		case c == '\n':
			return "", 0, errors.New("unterminated string")
		case strings.HasPrefix(src[i:], "$${"), strings.HasPrefix(src[i:], "%%{"):
			out.WriteString(src[i+1 : i+3])
			i += 2
		case strings.HasPrefix(src[i:], "${"), strings.HasPrefix(src[i:], "%{"):
			return "", 0, errors.New("string templates are not supported")
		case c == '\\':
			n, err := readHCLEscape(src[i:], &out)
			if err != nil {
				return "", 0, err
			}
			i += n - 1
		default:
			out.WriteByte(c)
		}
	}
	return "", 0, errors.New("unterminated string")
}

func readHCLEscape(src string, out *strings.Builder) (int, error) {
	if len(src) < 2 {
		return 0, errors.New("unterminated string")
	}
	switch src[1] {
	case 'n':
		out.WriteByte('\n')
	case 'r':
		out.WriteByte('\r')
	case 't':
		out.WriteByte('\t')
	case '"', '\\':
		out.WriteByte(src[1])
	case 'u', 'U':
		size := 4
		if src[1] == 'U' {
			size = 8
		}
		if len(src) < 2+size {
			return 0, errors.New("invalid unicode escape")
		}
		r, err := strconv.ParseUint(src[2:2+size], 16, 32)
		if err != nil || !utf8.ValidRune(rune(r)) {
			return 0, errors.New("invalid unicode escape")
		}
		out.WriteRune(rune(r))
		return 2 + size, nil
	default:
		return 0, fmt.Errorf("invalid escape \\%c", src[1])
	}
	return 2, nil
}

type hclParser struct {
	tokens []hclToken
	pos    int
}

func (p *hclParser) peek() (hclToken, bool) {
	if p.pos >= len(p.tokens) {
		return hclToken{}, false
	}
	return p.tokens[p.pos], true
}

func (p *hclParser) skipNewlines() {
	for p.pos < len(p.tokens) && p.tokens[p.pos].kind == hclNewline {
		p.pos++
	}
}

// body reads attributes and blocks until a closing brace (depth > 0) or the end of input.
func (p *hclParser) body(depth int) (*hclBody, error) {
	if depth > maxHCLDepth {
		return nil, errors.New("nesting too deep")
	}
	body := &hclBody{attrs: make(map[string]hclValue)}
	for {
		p.skipNewlines()
		tok, ok := p.peek()
		if !ok {
			if depth > 0 {
				return nil, errors.New("unclosed block")
			}
			return body, nil
		}
		if tok.kind == hclPunct && tok.text == "}" {
			if depth == 0 {
				return nil, errors.New("unexpected }")
			}
			return body, nil
		}
		if tok.kind != hclWord {
			return nil, fmt.Errorf("unexpected %q", tok.text)
		}
		p.pos++
		if next, ok := p.peek(); ok && next.kind == hclPunct && next.text == "=" {
			p.pos++
			value, err := p.expression(depth)
			if err != nil {
				return nil, err
			}
			// HCL rejects a repeated argument, so the first is kept.
			if _, exists := body.attrs[tok.text]; !exists {
				body.attrs[tok.text] = value
			}
			continue
		}
		block := hclBlock{kind: tok.text}
		for {
			next, ok := p.peek()
			if !ok {
				return nil, errors.New("unclosed block")
			}
			if next.kind == hclString || next.kind == hclWord {
				block.labels = append(block.labels, next.text)
				p.pos++
				continue
			}
			if next.kind != hclPunct || next.text != "{" {
				return nil, fmt.Errorf("unexpected %q in block header", next.text)
			}
			p.pos++
			break
		}
		nested, err := p.body(depth + 1)
		if err != nil {
			return nil, err
		}
		p.pos++ // the closing brace
		block.body = nested
		body.blocks = append(body.blocks, block)
	}
}

// expression consumes tokens up to a newline or closing brace outside brackets and
// keeps the value only when it is a string literal or a list of string literals.
func (p *hclParser) expression(depth int) (hclValue, error) {
	start := p.pos
	nesting := 0
	for p.pos < len(p.tokens) {
		tok := p.tokens[p.pos]
		if nesting == 0 && (tok.kind == hclNewline || tok.kind == hclPunct && tok.text == "}") {
			break
		}
		if tok.kind == hclPunct {
			switch tok.text {
			case "(", "[", "{":
				nesting++
				if depth+nesting > maxHCLDepth {
					return hclValue{}, errors.New("nesting too deep")
				}
			case ")", "]", "}":
				nesting--
			}
		}
		p.pos++
	}
	if nesting != 0 {
		return hclValue{}, errors.New("unclosed expression")
	}
	return literalValue(p.tokens[start:p.pos]), nil
}

func literalValue(tokens []hclToken) hclValue {
	if len(tokens) == 1 && tokens[0].kind == hclString {
		return hclValue{literal: true, str: &tokens[0].text}
	}
	if len(tokens) < 2 || !isHCLPunct(tokens[0], "[") || !isHCLPunct(tokens[len(tokens)-1], "]") {
		return hclValue{}
	}
	var list []string
	wantValue := true
	for _, tok := range tokens[1 : len(tokens)-1] {
		switch {
		case tok.kind == hclNewline:
		case wantValue && tok.kind == hclString:
			list = append(list, tok.text)
			wantValue = false
		case !wantValue && isHCLPunct(tok, ","):
			wantValue = true
		default:
			return hclValue{}
		}
	}
	return hclValue{literal: true, list: list}
}

func isHCLPunct(tok hclToken, text string) bool {
	return tok.kind == hclPunct && tok.text == text
}
