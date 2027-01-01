package terraform

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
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
	// hclTemplate is a string with interpolation or a heredoc, which only evaluation can read.
	hclTemplate
)

type hclToken struct {
	kind hclTokenKind
	text string
}

// hclBody holds the literal attributes and nested blocks of an HCL body.
// Values that are not string literals or lists or objects of them are recorded as non-literal.
type hclBody struct {
	attrs map[string]hclValue
	// order lists attribute names in source order.
	order  []string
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
	object  map[string]hclValue
}

func (v hclValue) asString() (string, bool) {
	if !v.literal || v.str == nil {
		return "", false
	}
	return *v.str, true
}

func (b *hclBody) stringAttr(name string) (string, bool) {
	return b.attrs[name].asString()
}

func (b *hclBody) listAttr(name string) []string {
	value := b.attrs[name]
	if !value.literal || value.str != nil || value.object != nil {
		return nil
	}
	return value.list
}

// parseHCL reads HCL native syntax structurally, without evaluating expressions.
// Templates and heredocs are non-literal values when templates is set and an error otherwise.
func parseHCL(content []byte, templates bool) (*hclBody, error) {
	tokens, err := tokenizeHCL(string(content), templates)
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

func tokenizeHCL(src string, templates bool) ([]hclToken, error) {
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
			if !templates {
				return nil, errors.New("heredoc strings are not supported")
			}
			n, err := skipHCLHeredoc(src[i:])
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, hclToken{kind: hclTemplate})
			i += n
		case c == '"':
			text, n, template, err := readHCLString(src[i:], templates, 0)
			if err != nil {
				return nil, err
			}
			kind := hclString
			if template {
				kind = hclTemplate
			}
			tokens = append(tokens, hclToken{kind: kind, text: text})
			i += n
		case isHCLWordStart(src[i:]):
			start := i
			for i < len(src) && isHCLWordStart(src[i:]) {
				_, size := utf8.DecodeRuneInString(src[i:])
				i += size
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

// isHCLWordStart reports whether src starts with a word character: ASCII letters, digits,
// _, - and . or a Unicode letter, digit or mark, which HCL identifiers allow.
func isHCLWordStart(src string) bool {
	if src == "" {
		return false
	}
	if src[0] < utf8.RuneSelf {
		return isHCLWordByte(src[0])
	}
	r, _ := utf8.DecodeRuneInString(src)
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r))
}

func isHCLWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}

// readHCLString reads a quoted string at the start of src, returning its value, its
// length and whether it holds a template sequence, which is an error unless templates is set.
func readHCLString(src string, templates bool, depth int) (string, int, bool, error) {
	if depth > maxHCLDepth {
		return "", 0, false, errors.New("nesting too deep")
	}
	var out strings.Builder
	template := false
	for i := 1; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '"':
			return out.String(), i + 1, template, nil
		case c == '\n':
			return "", 0, false, errors.New("unterminated string")
		case strings.HasPrefix(src[i:], "$${"), strings.HasPrefix(src[i:], "%%{"):
			out.WriteString(src[i+1 : i+3])
			i += 2
		case strings.HasPrefix(src[i:], "${"), strings.HasPrefix(src[i:], "%{"):
			if !templates {
				return "", 0, false, errors.New("string templates are not supported")
			}
			n, err := skipHCLInterpolation(src[i:], depth+1)
			if err != nil {
				return "", 0, false, err
			}
			template = true
			i += n - 1
		case c == '\\':
			n, err := readHCLEscape(src[i:], &out)
			if err != nil {
				return "", 0, false, err
			}
			i += n - 1
		default:
			out.WriteByte(c)
		}
	}
	return "", 0, false, errors.New("unterminated string")
}

// skipHCLInterpolation returns the length of the ${...} or %{...} sequence at the start of
// src, skipping comments and the quoted strings nested in it.
func skipHCLInterpolation(src string, depth int) (int, error) {
	if depth > maxHCLDepth {
		return 0, errors.New("nesting too deep")
	}
	braces := 0
	for i := 1; i < len(src); i++ {
		switch {
		case src[i] == '{':
			braces++
		case src[i] == '}':
			braces--
			if braces == 0 {
				return i + 1, nil
			}
		case src[i] == '"':
			_, n, _, err := readHCLString(src[i:], true, depth)
			if err != nil {
				return 0, err
			}
			i += n - 1
		case src[i] == '#' || strings.HasPrefix(src[i:], "//"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				return 0, errors.New("unterminated template sequence")
			}
			i += end - 1
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return 0, errors.New("unterminated comment")
			}
			i += end + 3
		case strings.HasPrefix(src[i:], "<<"):
			// A heredoc body is skipped by lines, so its quotes and braces are not read.
			n, err := skipHCLHeredoc(src[i:])
			if err != nil {
				return 0, err
			}
			i += n - 1
		}
	}
	return 0, errors.New("unterminated template sequence")
}

// skipHCLHeredoc returns the length of the <<MARKER or <<-MARKER heredoc at the start of
// src, up to its closing marker line.
func skipHCLHeredoc(src string) (int, error) {
	header, rest, ok := strings.Cut(src, "\n")
	if !ok {
		return 0, errors.New("unterminated heredoc")
	}
	marker := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(header, "<<"), "-"), "\r")
	if marker == "" || !isHCLIdentifier(marker) {
		return 0, errors.New("invalid heredoc marker")
	}
	n := len(header) + 1
	for rest != "" {
		line, next, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == marker {
			return n + len(strings.TrimSuffix(line, "\r")), nil
		}
		n += len(line) + 1
		rest = next
	}
	return 0, errors.New("unterminated heredoc")
}

func isHCLIdentifier(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' || !isHCLWordByte(c) || i == 0 && (c == '-' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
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
				body.order = append(body.order, tok.text)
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
	if len(tokens) >= 2 && isHCLPunct(tokens[0], "{") && isHCLPunct(tokens[len(tokens)-1], "}") {
		return objectValue(tokens[1 : len(tokens)-1])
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

// objectValue reads key = value members separated by commas or newlines. An object
// with any other shape, such as a for expression, is non-literal.
func objectValue(tokens []hclToken) hclValue {
	object := make(map[string]hclValue)
	start, nesting := 0, 0
	for i := 0; i <= len(tokens); i++ {
		if i < len(tokens) {
			tok := tokens[i]
			if tok.kind == hclPunct {
				switch tok.text {
				case "(", "[", "{":
					nesting++
				case ")", "]", "}":
					nesting--
				}
			}
			if nesting > 0 || tok.kind != hclNewline && !isHCLPunct(tok, ",") {
				continue
			}
		}
		member := tokens[start:i]
		start = i + 1
		if len(member) == 0 {
			continue
		}
		if len(member) < 3 || member[0].kind != hclWord && member[0].kind != hclString ||
			!isHCLPunct(member[1], "=") && !isHCLPunct(member[1], ":") {
			return hclValue{}
		}
		if _, exists := object[member[0].text]; !exists {
			object[member[0].text] = literalValue(member[2:])
		}
	}
	return hclValue{literal: true, object: object}
}
