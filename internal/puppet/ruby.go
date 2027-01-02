package puppet

import (
	"bytes"
	"strings"
)

type tokenKind int

const (
	tokenOther tokenKind = iota
	tokenString
	tokenSymbol
	tokenLabel
	tokenIdent
	tokenRocket
	tokenComma
	tokenOpen
	tokenClose
	tokenEnd
)

type token struct {
	kind tokenKind
	text string
	// dynamic marks a string with interpolation, whose value is unknown.
	dynamic bool
}

// rubyStatements splits top-level Ruby statements into tokens. Statements inside blocks and
// conditionals are dropped, since whether they run is not known without evaluating Ruby.
func rubyStatements(content []byte) [][]token {
	var statements [][]token
	var current []token
	nesting, depth := 0, 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		if depth == 0 && !opensScope(current) {
			statements = append(statements, current)
		}
		depth = max(depth+scopeChange(current), 0)
		current = nil
	}
	lexer := rubyLexer{src: content, lineStart: true}
	for {
		tok, ok := lexer.next()
		if !ok {
			break
		}
		switch tok.kind {
		case tokenEnd:
			if continues(current) || nesting > 0 && !lexer.startsDeclaration() {
				continue
			}
			nesting = 0
			flush()
			continue
		case tokenOpen:
			nesting++
		case tokenClose:
			nesting = max(nesting-1, 0)
		}
		current = append(current, tok)
	}
	flush()
	return statements
}

func continues(tokens []token) bool {
	if len(tokens) == 0 {
		return false
	}
	switch tokens[len(tokens)-1].kind {
	case tokenComma, tokenRocket, tokenLabel:
		return true
	}
	return false
}

var scopeOpeners = map[string]bool{
	"if": true, "unless": true, "case": true, "while": true, "until": true, "for": true,
	"begin": true, "def": true, "class": true, "module": true,
}

func opensScope(tokens []token) bool {
	return tokens[0].kind == tokenIdent && scopeOpeners[tokens[0].text]
}

func scopeChange(tokens []token) int {
	change := 0
	if opensScope(tokens) {
		change++
	}
	for _, tok := range tokens {
		if tok.kind != tokenIdent {
			continue
		}
		switch tok.text {
		case "do":
			change++
		case "end":
			change--
		}
	}
	return change
}

type rubyLexer struct {
	src       []byte
	pos       int
	lineStart bool
	heredocs  []string
}

func (l *rubyLexer) next() (token, bool) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if l.lineStart && c == '=' && hasWord(l.src[l.pos:], "=begin") {
			l.skipBlockComment()
			continue
		}
		l.lineStart = false
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
		case c == '\\' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n':
			l.pos += 2
		case c == '\n':
			l.pos++
			l.lineStart = true
			l.skipHeredocBodies()
			return token{kind: tokenEnd}, true
		case c == ';':
			l.pos++
			return token{kind: tokenEnd}, true
		case c == '#':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		case c == '\'' || c == '"':
			return l.string(c), true
		case c == '<' && l.heredoc():
			return token{kind: tokenString, dynamic: true}, true
		case c == ':' && l.pos+1 < len(l.src) && isIdentStart(l.src[l.pos+1]):
			l.pos++
			return token{kind: tokenSymbol, text: l.ident()}, true
		case c == '=' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '>':
			l.pos += 2
			return token{kind: tokenRocket}, true
		case c == ',':
			l.pos++
			return token{kind: tokenComma}, true
		case c == '(' || c == '[' || c == '{':
			l.pos++
			return token{kind: tokenOpen, text: string(c)}, true
		case c == ')' || c == ']' || c == '}':
			l.pos++
			return token{kind: tokenClose, text: string(c)}, true
		case isIdentStart(c):
			word := l.ident()
			if l.pos < len(l.src) && l.src[l.pos] == ':' && (l.pos+1 == len(l.src) || l.src[l.pos+1] != ':') {
				l.pos++
				return token{kind: tokenLabel, text: word}, true
			}
			return token{kind: tokenIdent, text: word}, true
		default:
			l.pos++
			return token{kind: tokenOther, text: string(c)}, true
		}
	}
	return token{}, false
}

// startsDeclaration reports whether the next line begins with a Puppetfile method, which
// ends a statement left open by an unclosed parenthesis.
func (l *rubyLexer) startsDeclaration() bool {
	peek := *l
	peek.heredocs = nil
	tok, ok := peek.next()
	return ok && tok.kind == tokenIdent && (tok.text == "mod" || tok.text == "forge" || tok.text == "moduledir")
}

func (l *rubyLexer) ident() string {
	start := l.pos
	for l.pos < len(l.src) && (isIdentStart(l.src[l.pos]) || l.src[l.pos] >= '0' && l.src[l.pos] <= '9') {
		l.pos++
	}
	if l.pos < len(l.src) && (l.src[l.pos] == '?' || l.src[l.pos] == '!') {
		l.pos++
	}
	return string(l.src[start:l.pos])
}

// string reads a quoted literal. A double-quoted string with #{}, #@ or #$ is dynamic.
func (l *rubyLexer) string(quote byte) token {
	l.pos++
	var b strings.Builder
	tok := token{kind: tokenString}
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		l.pos++
		switch {
		case c == quote:
			tok.text = b.String()
			return tok
		case c == '\\' && l.pos < len(l.src):
			next := l.src[l.pos]
			l.pos++
			switch {
			case quote == '\'' && next != '\'' && next != '\\':
				b.WriteByte('\\')
				b.WriteByte(next)
			case quote == '"' && next == 'n':
				b.WriteByte('\n')
			case quote == '"' && next == 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(next)
			}
		case quote == '"' && c == '#' && l.pos < len(l.src) && strings.IndexByte("{@$", l.src[l.pos]) >= 0:
			tok.dynamic = true
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	// An unterminated string runs to the end of the file, so nothing after it is read.
	tok.dynamic = true
	return tok
}

// heredoc reads a <<ID, <<-ID or <<~ID opener and queues its body to be skipped.
func (l *rubyLexer) heredoc() bool {
	rest := l.src[l.pos:]
	if len(rest) < 3 || rest[1] != '<' {
		return false
	}
	i := 2
	squiggly := rest[i] == '-' || rest[i] == '~'
	if squiggly {
		i++
	}
	var id string
	switch {
	case i < len(rest) && (rest[i] == '\'' || rest[i] == '"'):
		end := bytes.IndexByte(rest[i+1:], rest[i])
		if end <= 0 || bytes.IndexByte(rest[i+1:i+1+end], '\n') >= 0 {
			return false
		}
		id = string(rest[i+1 : i+1+end])
		i += end + 2
	// A bare <<word is read as a shift unless the word is uppercase, as Ruby reads <<a.
	case i < len(rest) && isIdentStart(rest[i]) && (squiggly || rest[i] < 'a'):
		start := i
		for i < len(rest) && (isIdentStart(rest[i]) || rest[i] >= '0' && rest[i] <= '9') {
			i++
		}
		id = string(rest[start:i])
	default:
		return false
	}
	l.heredocs = append(l.heredocs, id)
	l.pos += i
	return true
}

func (l *rubyLexer) skipHeredocBodies() {
	for _, id := range l.heredocs {
		for l.pos < len(l.src) {
			line := l.src[l.pos:]
			if end := bytes.IndexByte(line, '\n'); end >= 0 {
				line = line[:end+1]
			}
			l.pos += len(line)
			if string(bytes.TrimSpace(line)) == id {
				break
			}
		}
	}
	l.heredocs = l.heredocs[:0]
}

func (l *rubyLexer) skipBlockComment() {
	for l.pos < len(l.src) {
		line := l.src[l.pos:]
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line = line[:end+1]
		}
		l.pos += len(line)
		if hasWord(line, "=end") {
			return
		}
	}
}

func hasWord(line []byte, word string) bool {
	if !bytes.HasPrefix(line, []byte(word)) {
		return false
	}
	return len(line) == len(word) || strings.IndexByte(" \t\r\n", line[len(word)]) >= 0
}

func isIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

type valueKind int

const (
	valueNone valueKind = iota
	valueString
	valueSymbol
	valueBool
	valueNil
)

type rubyValue struct {
	kind valueKind
	text string
}

type rubyOption struct {
	key   string
	value rubyValue
}

type rubyOptions []rubyOption

func (opts rubyOptions) get(key string) (rubyValue, bool) {
	for _, opt := range opts {
		if opt.key == key {
			return opt.value, true
		}
	}
	return rubyValue{}, false
}

func (opts rubyOptions) has(key string) bool {
	_, ok := opts.get(key)
	return ok
}

// text returns a string option, or a symbol option's name as Ruby's to_s gives it.
func (opts rubyOptions) text(key string) string {
	value, _ := opts.get(key)
	if value.kind == valueString {
		return value.text
	}
	if value.kind == valueSymbol && key == "type" {
		return value.text
	}
	return ""
}

// truthy follows Ruby: everything but false and nil is true.
func (opts rubyOptions) truthy(key string) bool {
	value, ok := opts.get(key)
	return ok && value.kind != valueNil && (value.kind != valueBool || value.text == "true")
}

func (opts rubyOptions) keys() []string {
	keys := make([]string, len(opts))
	for i, opt := range opts {
		keys[i] = opt.key
	}
	return keys
}

type rubyCall struct {
	name string
	args []rubyValue
	opts rubyOptions
}

// parseCall accepts a method call whose arguments are all literals: strings, symbols,
// booleans and nil, with trailing key => value or key: value options.
func parseCall(tokens []token) (rubyCall, bool) {
	if tokens[0].kind != tokenIdent {
		return rubyCall{}, false
	}
	call := rubyCall{name: tokens[0].text}
	rest := tokens[1:]
	if len(rest) > 0 && rest[0].kind == tokenOpen && rest[0].text == "(" {
		if rest[len(rest)-1].kind != tokenClose || rest[len(rest)-1].text != ")" {
			return rubyCall{}, false
		}
		rest = rest[1 : len(rest)-1]
	}
	for len(rest) > 0 {
		var ok bool
		switch {
		case rest[0].kind == tokenLabel:
			ok = call.addOption(rest[0].text, rest[1:])
			rest = rest[1:]
		case len(rest) > 1 && rest[0].kind == tokenSymbol && rest[1].kind == tokenRocket:
			ok = call.addOption(rest[0].text, rest[2:])
			rest = rest[2:]
		default:
			var value rubyValue
			value, ok = literal(rest[0])
			ok = ok && len(call.opts) == 0
			call.args = append(call.args, value)
		}
		if !ok {
			return rubyCall{}, false
		}
		rest = rest[1:]
		if len(rest) > 0 {
			if rest[0].kind != tokenComma || len(rest) == 1 {
				return rubyCall{}, false
			}
			rest = rest[1:]
		}
	}
	return call, true
}

func (call *rubyCall) addOption(key string, rest []token) bool {
	if len(rest) == 0 || call.opts.has(key) {
		return false
	}
	value, ok := literal(rest[0])
	if ok {
		call.opts = append(call.opts, rubyOption{key: key, value: value})
	}
	return ok
}

func literal(tok token) (rubyValue, bool) {
	switch tok.kind {
	case tokenString:
		return rubyValue{kind: valueString, text: tok.text}, !tok.dynamic
	case tokenSymbol:
		return rubyValue{kind: valueSymbol, text: tok.text}, true
	case tokenIdent:
		switch tok.text {
		case "true", "false":
			return rubyValue{kind: valueBool, text: tok.text}, true
		case "nil":
			return rubyValue{kind: valueNil}, true
		}
	}
	return rubyValue{}, false
}
