package rebar

import (
	"fmt"
	"strings"
)

type termKind int

const (
	termAtom termKind = iota
	termString
	termNumber
	termTuple
	termList
	termMap
)

// erlTerm is an Erlang term; a map holds alternating keys and values.
type erlTerm struct {
	kind  termKind
	value string
	items []erlTerm
}

func (t erlTerm) isAtom(name string) bool { return t.kind == termAtom && t.value == name }

// tagged returns the elements of a tuple whose first element is the atom tag.
func (t erlTerm) tagged(tag string) ([]erlTerm, bool) {
	if t.kind != termTuple || len(t.items) == 0 || !t.items[0].isAtom(tag) {
		return nil, false
	}
	return t.items[1:], true
}

// property returns the value of {key, Value} in a proplist.
func property(list erlTerm, key string) (erlTerm, bool) {
	if list.kind != termList {
		return erlTerm{}, false
	}
	for _, item := range list.items {
		if rest, ok := item.tagged(key); ok && len(rest) == 1 {
			return rest[0], true
		}
	}
	return erlTerm{}, false
}

// parseErlangTerms reads dot-terminated terms, as file:consult/1 does.
func parseErlangTerms(src string) ([]erlTerm, error) {
	reader := &termReader{src: src}
	var terms []erlTerm
	for {
		reader.skipSpace()
		if reader.eof() {
			return terms, nil
		}
		term, err := reader.term()
		if err != nil {
			return nil, err
		}
		reader.skipSpace()
		if reader.eof() || reader.src[reader.pos] != '.' {
			return nil, reader.errorf("expected '.' after term")
		}
		reader.pos++
		terms = append(terms, term)
	}
}

// maxTermDepth bounds term nesting so hostile input cannot exhaust the stack.
const maxTermDepth = 100

type termReader struct {
	src   string
	pos   int
	depth int
}

func (r *termReader) eof() bool { return r.pos >= len(r.src) }

func (r *termReader) errorf(format string, args ...any) error {
	line := strings.Count(r.src[:min(r.pos, len(r.src))], "\n") + 1
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

func (r *termReader) skipSpace() {
	for !r.eof() {
		switch r.src[r.pos] {
		case '%':
			for !r.eof() && r.src[r.pos] != '\n' {
				r.pos++
			}
		case ' ', '\t', '\n', '\r':
			r.pos++
		default:
			return
		}
	}
}

func (r *termReader) consume(token string) bool {
	r.skipSpace()
	if strings.HasPrefix(r.src[r.pos:], token) {
		r.pos += len(token)
		return true
	}
	return false
}

func (r *termReader) term() (erlTerm, error) {
	r.depth++
	defer func() { r.depth-- }()
	if r.depth > maxTermDepth {
		return erlTerm{}, r.errorf("terms nested deeper than %d", maxTermDepth)
	}
	r.skipSpace()
	if r.eof() {
		return erlTerm{}, r.errorf("unexpected end of input")
	}
	switch c := r.src[r.pos]; {
	case c == '{':
		r.pos++
		items, err := r.sequence("}")
		return erlTerm{kind: termTuple, items: items}, err
	case c == '[':
		r.pos++
		return r.list()
	case c == '"':
		return r.strings()
	case c == '\'':
		value, err := r.quoted('\'')
		return erlTerm{kind: termAtom, value: value}, err
	case strings.HasPrefix(r.src[r.pos:], "<<"):
		r.pos += 2
		return r.binary()
	case strings.HasPrefix(r.src[r.pos:], "#{"):
		r.pos += 2
		return r.mapTerm()
	case c == '$':
		return r.char()
	case c == '-' || isDigit(c):
		return r.number(), nil
	case isAtomStart(c):
		start := r.pos
		for !r.eof() && isAtomChar(r.src[r.pos]) {
			r.pos++
		}
		return erlTerm{kind: termAtom, value: r.src[start:r.pos]}, nil
	}
	return erlTerm{}, r.errorf("unexpected character %q", r.src[r.pos])
}

// sequence reads comma separated terms up to the closing token.
func (r *termReader) sequence(closing string) ([]erlTerm, error) {
	var items []erlTerm
	if r.consume(closing) {
		return items, nil
	}
	for {
		item, err := r.term()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if r.consume(closing) {
			return items, nil
		}
		if !r.consume(",") {
			return nil, r.errorf("expected ',' or %q", closing)
		}
	}
}

func (r *termReader) list() (erlTerm, error) {
	list := erlTerm{kind: termList}
	if r.consume("]") {
		return list, nil
	}
	for {
		item, err := r.term()
		if err != nil {
			return list, err
		}
		list.items = append(list.items, item)
		switch {
		case r.consume("]"):
			return list, nil
		case r.consume("|"):
			tail, err := r.term()
			if err != nil {
				return list, err
			}
			if tail.kind == termList {
				list.items = append(list.items, tail.items...)
			}
			if !r.consume("]") {
				return list, r.errorf("expected ']' after list tail")
			}
			return list, nil
		case !r.consume(","):
			return list, r.errorf("expected ',' or ']'")
		}
	}
}

// strings reads a string literal and any literals adjacent to it.
func (r *termReader) strings() (erlTerm, error) {
	var value strings.Builder
	for {
		part, err := r.quoted('"')
		if err != nil {
			return erlTerm{}, err
		}
		value.WriteString(part)
		r.skipSpace()
		if r.eof() || r.src[r.pos] != '"' {
			return erlTerm{kind: termString, value: value.String()}, nil
		}
	}
}

func (r *termReader) quoted(quote byte) (string, error) {
	r.pos++
	var value strings.Builder
	for !r.eof() {
		c := r.src[r.pos]
		r.pos++
		switch {
		case c == quote:
			return value.String(), nil
		case c == '\\' && !r.eof():
			value.WriteByte(unescape(r.src[r.pos]))
			r.pos++
		default:
			value.WriteByte(c)
		}
	}
	return "", r.errorf("unterminated quoted text")
}

// binary reads <<...>>, keeping only the text of its string segments.
func (r *termReader) binary() (erlTerm, error) {
	binary := erlTerm{kind: termString}
	if r.consume(">>") {
		return binary, nil
	}
	for {
		segment, err := r.term()
		if err != nil {
			return binary, err
		}
		if segment.kind == termString {
			binary.value += segment.value
		}
		if r.consume(":") {
			if _, err := r.term(); err != nil {
				return binary, err
			}
		}
		if r.consume("/") {
			for !r.eof() && (isAtomChar(r.src[r.pos]) || r.src[r.pos] == '-') {
				r.pos++
			}
		}
		if r.consume(">>") {
			return binary, nil
		}
		if !r.consume(",") {
			return binary, r.errorf("expected ',' or '>>'")
		}
	}
}

func (r *termReader) mapTerm() (erlTerm, error) {
	result := erlTerm{kind: termMap}
	if r.consume("}") {
		return result, nil
	}
	for {
		key, err := r.term()
		if err != nil {
			return result, err
		}
		if !r.consume("=>") && !r.consume(":=") {
			return result, r.errorf("expected '=>' in map")
		}
		value, err := r.term()
		if err != nil {
			return result, err
		}
		result.items = append(result.items, key, value)
		if r.consume("}") {
			return result, nil
		}
		if !r.consume(",") {
			return result, r.errorf("expected ',' or '}'")
		}
	}
}

func (r *termReader) char() (erlTerm, error) {
	r.pos++
	if r.eof() {
		return erlTerm{}, r.errorf("unexpected end of input")
	}
	c := r.src[r.pos]
	r.pos++
	if c == '\\' && !r.eof() {
		c = unescape(r.src[r.pos])
		r.pos++
	}
	return erlTerm{kind: termNumber, value: string(c)}, nil
}

// number reads integers, floats and based integers such as 16#ff.
func (r *termReader) number() erlTerm {
	start := r.pos
	if r.src[r.pos] == '-' {
		r.pos++
	}
	for !r.eof() && (isAtomChar(r.src[r.pos]) || r.src[r.pos] == '#') {
		r.pos++
	}
	if r.pos+1 < len(r.src) && r.src[r.pos] == '.' && isDigit(r.src[r.pos+1]) {
		r.pos++
		for !r.eof() {
			c := r.src[r.pos]
			exponentSign := (c == '+' || c == '-') && (r.src[r.pos-1] == 'e' || r.src[r.pos-1] == 'E')
			if !isAtomChar(c) && !exponentSign {
				break
			}
			r.pos++
		}
	}
	return erlTerm{kind: termNumber, value: r.src[start:r.pos]}
}

func unescape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	case 'r':
		return '\r'
	case 's':
		return ' '
	}
	return c
}

func isDigit(c byte) bool     { return c >= '0' && c <= '9' }
func isAtomStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func isAtomChar(c byte) bool  { return isAtomStart(c) || isDigit(c) || c == '@' }
