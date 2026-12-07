package clojure

import (
	"fmt"
	"strings"
)

type ednKind int

const (
	ednKeyword ednKind = iota
	ednSymbol
	ednString
	ednScalar
	ednMap
	ednVector
	ednList
	ednSet
)

// ednValue is an EDN value; a map holds alternating keys and values.
type ednValue struct {
	kind  ednKind
	text  string
	items []ednValue
}

// get returns the value of the keyword key, written without its colon.
func (v ednValue) get(key string) (ednValue, bool) {
	if v.kind != ednMap {
		return ednValue{}, false
	}
	for index := 0; index+1 < len(v.items); index += 2 {
		if k := v.items[index]; k.kind == ednKeyword && k.text == key {
			return v.items[index+1], true
		}
	}
	return ednValue{}, false
}

// str returns the text of a string value.
func (v ednValue) str(key string) string {
	if value, ok := v.get(key); ok && value.kind == ednString {
		return value.text
	}
	return ""
}

// maxEDNDepth bounds nesting so hostile input cannot exhaust the stack.
const maxEDNDepth = 100

// parseEDN reads the single top-level value of an EDN file.
func parseEDN(src string) (ednValue, error) {
	reader := &ednReader{src: src}
	value, err := reader.value()
	if err != nil {
		return ednValue{}, err
	}
	reader.skipSpace()
	if reader.err != nil {
		return ednValue{}, reader.err
	}
	if !reader.eof() {
		return ednValue{}, reader.errorf("unexpected content after the top-level value")
	}
	return value, nil
}

type ednReader struct {
	src   string
	pos   int
	depth int
	err   error
}

func (r *ednReader) eof() bool { return r.pos >= len(r.src) }

func (r *ednReader) errorf(format string, args ...any) error {
	line := strings.Count(r.src[:min(r.pos, len(r.src))], "\n") + 1
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

// skipSpace skips white space, commas, ; comments and #_ discarded forms.
func (r *ednReader) skipSpace() {
	for !r.eof() {
		switch c := r.src[r.pos]; {
		case c == ';':
			for !r.eof() && r.src[r.pos] != '\n' {
				r.pos++
			}
		case c == ',' || c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			r.pos++
		case strings.HasPrefix(r.src[r.pos:], "#_"):
			r.pos += 2
			if _, err := r.value(); err != nil {
				r.err = err
				return
			}
		default:
			return
		}
	}
}

func (r *ednReader) value() (ednValue, error) {
	r.depth++
	defer func() { r.depth-- }()
	if r.depth > maxEDNDepth {
		return ednValue{}, r.errorf("values nested deeper than %d", maxEDNDepth)
	}
	r.skipSpace()
	if r.err != nil {
		return ednValue{}, r.err
	}
	if r.eof() {
		return ednValue{}, r.errorf("unexpected end of input")
	}
	switch c := r.src[r.pos]; {
	case c == '{':
		r.pos++
		return r.collection(ednMap, '}')
	case c == '[':
		r.pos++
		return r.collection(ednVector, ']')
	case c == '(':
		r.pos++
		return r.collection(ednList, ')')
	case strings.HasPrefix(r.src[r.pos:], "#{"):
		r.pos += 2
		return r.collection(ednSet, '}')
	case c == '#':
		r.pos++
		tag := r.token()
		if strings.HasPrefix(tag, "#") {
			// Symbolic values such as ##Inf stand alone.
			return ednValue{kind: ednScalar, text: "#" + tag}, nil
		}
		if ns, ok := strings.CutPrefix(tag, ":"); ok {
			return r.namespacedMap(ns)
		}
		// A tagged literal such as #inst "..." reads as the value it tags.
		return r.value()
	case c == '^':
		// Metadata attaches to the next value and is dropped.
		r.pos++
		if _, err := r.value(); err != nil {
			return ednValue{}, err
		}
		return r.value()
	case c == '"':
		return r.stringValue()
	case c == '\\':
		r.pos++
		start := r.pos
		if !r.eof() {
			r.pos++
		}
		for !r.eof() && isEDNTokenChar(r.src[r.pos]) {
			r.pos++
		}
		return ednValue{kind: ednScalar, text: r.src[start:r.pos]}, nil
	case c == ':':
		r.pos++
		return ednValue{kind: ednKeyword, text: r.token()}, nil
	case c == ')' || c == ']' || c == '}':
		return ednValue{}, r.errorf("unexpected %q", c)
	}
	token := r.token()
	if token == "" {
		return ednValue{}, r.errorf("unexpected character %q", r.src[r.pos])
	}
	if c := token[0]; c >= '0' && c <= '9' || (len(token) > 1 && (c == '-' || c == '+') && token[1] >= '0' && token[1] <= '9') {
		return ednValue{kind: ednScalar, text: token}, nil
	}
	return ednValue{kind: ednSymbol, text: token}, nil
}

func (r *ednReader) collection(kind ednKind, closing byte) (ednValue, error) {
	collection := ednValue{kind: kind}
	for {
		r.skipSpace()
		if r.err != nil {
			return ednValue{}, r.err
		}
		if r.eof() {
			return ednValue{}, r.errorf("expected %q", closing)
		}
		if r.src[r.pos] == closing {
			r.pos++
			if kind == ednMap && len(collection.items)%2 != 0 {
				return ednValue{}, r.errorf("map has a key without a value")
			}
			return collection, nil
		}
		item, err := r.value()
		if err != nil {
			return ednValue{}, err
		}
		collection.items = append(collection.items, item)
	}
}

// namespacedMap reads the map of #:ns{...}, qualifying its bare keys with ns.
func (r *ednReader) namespacedMap(ns string) (ednValue, error) {
	if ns == "" || ns == ":" {
		return ednValue{}, r.errorf("unsupported namespaced map prefix %q", "#:"+ns)
	}
	value, err := r.value()
	if err != nil {
		return ednValue{}, err
	}
	if value.kind != ednMap {
		return ednValue{}, r.errorf("namespaced map prefix %q is not followed by a map", "#:"+ns)
	}
	for index := 0; index < len(value.items); index += 2 {
		key := &value.items[index]
		if key.kind != ednKeyword && key.kind != ednSymbol {
			continue
		}
		if plain, ok := strings.CutPrefix(key.text, "_/"); ok {
			key.text = plain
		} else if !strings.Contains(key.text, "/") {
			key.text = ns + "/" + key.text
		}
	}
	return value, nil
}

func (r *ednReader) stringValue() (ednValue, error) {
	r.pos++
	var value strings.Builder
	for !r.eof() {
		c := r.src[r.pos]
		r.pos++
		switch {
		case c == '"':
			return ednValue{kind: ednString, text: value.String()}, nil
		case c == '\\' && !r.eof():
			escaped := r.src[r.pos]
			r.pos++
			switch escaped {
			case 'n':
				value.WriteByte('\n')
			case 't':
				value.WriteByte('\t')
			case 'r':
				value.WriteByte('\r')
			default:
				value.WriteByte(escaped)
			}
		default:
			value.WriteByte(c)
		}
	}
	return ednValue{}, r.errorf("unterminated string")
}

func (r *ednReader) token() string {
	start := r.pos
	for !r.eof() && isEDNTokenChar(r.src[r.pos]) {
		r.pos++
	}
	return r.src[start:r.pos]
}

func isEDNTokenChar(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\f', ',', '"', ';', '(', ')', '[', ']', '{', '}', '\\', '^':
		return false
	}
	return true
}
