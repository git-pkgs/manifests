package puppet

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

type tokenKind int

const (
	tokenOther tokenKind = iota
	tokenString
	tokenSymbol
	tokenLabel
	tokenIdent
	tokenNumber
	tokenRocket
	tokenComma
	tokenOpen
	tokenClose
	tokenEnd
)

type token struct {
	kind tokenKind
	text string
	// dynamic marks a literal whose value is unknown, such as a string with interpolation.
	dynamic bool
	spaced  bool
}

// rubyStatements splits top-level Ruby statements into tokens. Statements inside blocks and
// conditionals are dropped, since whether they run is not known without evaluating Ruby.
func rubyStatements(content []byte) [][]token {
	var statements [][]token
	var current []token
	var open []string
	depth := 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		if depth == 0 {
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
			// Only an unclosed ( is recovered from, so a brace block body stays in its statement.
			recovered := len(open) > 0 && onlyParentheses(open) && lexer.startsDeclaration()
			if !recovered && (continues(current) || len(open) > 0) {
				continue
			}
			open = nil
			flush()
			continue
		case tokenOpen:
			open = append(open, tok.text)
		case tokenClose:
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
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

func onlyParentheses(open []string) bool {
	for _, delimiter := range open {
		if delimiter != "(" {
			return false
		}
	}
	return true
}

// keywords are the words after which an expression starts, so a following if is a new
// conditional rather than a modifier.
var keywords = map[string]bool{
	"and": true, "or": true, "not": true, "then": true, "do": true, "else": true, "elsif": true,
	"when": true, "in": true, "return": true, "if": true, "unless": true, "while": true,
	"until": true, "for": true, "case": true, "begin": true, "def": true, "class": true, "module": true,
}

// endsValue reports whether a token can end an expression, which makes a following
// if or while a modifier and a following / or % an operator.
func endsValue(tok token) bool {
	switch tok.kind {
	case tokenString, tokenSymbol, tokenNumber, tokenClose:
		return true
	case tokenIdent:
		return !keywords[tok.text]
	}
	return false
}

func scopeChange(tokens []token) int {
	change, loopHead := 0, false
	for i, tok := range tokens {
		if tok.kind != tokenIdent || i > 0 && tokens[i-1].kind == tokenOther && tokens[i-1].text == "." {
			continue
		}
		start := i == 0 || !endsValue(tokens[i-1])
		switch tok.text {
		case "if", "unless", "case", "begin", "class", "module":
			if start {
				change++
			}
		case "while", "until", "for":
			if start {
				change++
				loopHead = true
			}
		case "def":
			if !endlessDef(tokens[i+1:]) {
				change++
			}
		case "do":
			// The do of while, until and for belongs to the loop scope.
			if loopHead {
				loopHead = false
			} else {
				change++
			}
		case "end":
			change--
		}
	}
	return change
}

// endlessDef reports whether a def is Ruby's def name = expr form, which has no end.
func endlessDef(rest []token) bool {
	i := 0
	for i < len(rest) && (rest[i].kind == tokenIdent || rest[i].kind == tokenOther && rest[i].text == ".") {
		i++
	}
	if i == 0 {
		return false
	}
	params := false
	if i < len(rest) && rest[i].kind == tokenOpen && rest[i].text == "(" {
		for depth := 0; i < len(rest); i++ {
			switch rest[i].kind {
			case tokenOpen:
				depth++
			case tokenClose:
				depth--
			}
			if depth == 0 {
				i++
				params = true
				break
			}
		}
	}
	// A setter such as def name=(value) has no space before its =.
	return i < len(rest) && rest[i].kind == tokenOther && rest[i].text == "=" && (params || rest[i].spaced)
}

type rubyLexer struct {
	src        []byte
	pos        int
	lineStart  bool
	heredocs   []string
	spaced     bool
	afterValue bool
	afterIdent bool
	previous   token
	// locals holds assigned names, which Ruby reads as variables, so x <<y shifts.
	locals map[string]bool
}

func (l *rubyLexer) next() (token, bool) {
	l.spaced = false
	tok, ok := l.scan()
	if ok {
		tok.spaced = l.spaced
		if tok.kind == tokenOther && tok.text == "=" && l.previous.kind == tokenIdent &&
			(l.pos == len(l.src) || l.src[l.pos] != '=' && l.src[l.pos] != '~') {
			if l.locals == nil {
				l.locals = make(map[string]bool)
			}
			l.locals[l.previous.text] = true
		}
		l.afterValue = endsValue(tok)
		l.afterIdent = tok.kind == tokenIdent && l.afterValue && !l.locals[tok.text]
		l.previous = tok
	}
	return tok, ok
}

// expressionStart reports whether an operand can start here, following Ruby's rule that
// puts /x/ passes a regex while x / y divides.
func (l *rubyLexer) expressionStart(width int) bool {
	if !l.afterValue {
		return true
	}
	after := l.pos + width
	return l.afterIdent && l.spaced && after < len(l.src) && strings.IndexByte(" \t\r\n=", l.src[after]) < 0
}

func (l *rubyLexer) scan() (token, bool) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if l.lineStart && c == '=' && hasWord(l.src[l.pos:], "=begin") {
			l.skipBlockComment()
			continue
		}
		if l.lineStart && c == '_' && isEndMarker(l.src[l.pos:]) {
			// Ruby reads everything after __END__ as data.
			l.pos = len(l.src)
			break
		}
		l.lineStart = false
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
			l.spaced = true
		case c == '\\' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n':
			l.pos += 2
			l.spaced = true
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
		case c == '<' && l.expressionStart(2) && l.heredoc():
			return token{kind: tokenString, dynamic: true}, true
		case c == '%' && l.expressionStart(1) && l.percentLiteral():
			return token{kind: tokenString, dynamic: true}, true
		case c == '/' && l.expressionStart(1):
			l.regex()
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
		case c >= '0' && c <= '9':
			start := l.pos
			for l.pos < len(l.src) && (isIdentStart(l.src[l.pos]) || l.src[l.pos] >= '0' && l.src[l.pos] <= '9') {
				l.pos++
			}
			return token{kind: tokenNumber, text: string(l.src[start:l.pos])}, true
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

func isEndMarker(rest []byte) bool {
	rest, ok := bytes.CutPrefix(rest, []byte("__END__"))
	return ok && (len(rest) == 0 || rest[0] == '\n' || rest[0] == '\r' && len(rest) > 1 && rest[1] == '\n')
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

// string reads a quoted literal. A double-quoted string with #{}, #@ or #$, or with an
// escape this reader does not decode, is dynamic.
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
		case c == '\\' && quote == '\'' && l.pos < len(l.src):
			next := l.src[l.pos]
			l.pos++
			if next != '\'' && next != '\\' {
				b.WriteByte('\\')
			}
			b.WriteByte(next)
		case c == '\\' && l.pos < len(l.src):
			if !l.escape(&b) {
				tok.dynamic = true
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

var simpleEscapes = map[byte]byte{
	'n': '\n', 't': '\t', 's': ' ', 'r': '\r', 'e': 0x1b, 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v',
}

// escape decodes one double-quoted escape after its backslash, reporting false for the
// control and meta forms it leaves undecoded.
func (l *rubyLexer) escape(b *strings.Builder) bool {
	next := l.src[l.pos]
	l.pos++
	if decoded, ok := simpleEscapes[next]; ok {
		b.WriteByte(decoded)
		return true
	}
	switch {
	case next == '\n':
		return true
	case next == 'u' && l.pos < len(l.src) && l.src[l.pos] == '{':
		end := bytes.IndexByte(l.src[l.pos:], '}')
		if end < 0 {
			return false
		}
		codes := strings.Fields(string(l.src[l.pos+1 : l.pos+end]))
		l.pos += end + 1
		for _, code := range codes {
			if !writeCode(b, code, 16, 6) {
				return false
			}
		}
		return len(codes) > 0
	case next == 'u':
		return l.writeDigits(b, 16, 4, 4)
	case next == 'x':
		return l.writeDigits(b, 16, 1, 2)
	case next >= '0' && next <= '7':
		l.pos--
		return l.writeDigits(b, 8, 1, 3)
	case next == 'c' || next == 'C' || next == 'M':
		return false
	}
	b.WriteByte(next)
	return true
}

func (l *rubyLexer) writeDigits(b *strings.Builder, base, minDigits, maxDigits int) bool {
	n := 0
	for n < maxDigits && l.pos+n < len(l.src) && isDigit(l.src[l.pos+n], base) {
		n++
	}
	code := string(l.src[l.pos : l.pos+n])
	l.pos += n
	return n >= minDigits && writeCode(b, code, base, maxDigits)
}

func writeCode(b *strings.Builder, code string, base, maxDigits int) bool {
	if len(code) > maxDigits {
		return false
	}
	value, err := strconv.ParseUint(code, base, 32)
	if err != nil {
		return false
	}
	if base == 16 && maxDigits >= 4 {
		if !utf8.ValidRune(rune(value)) {
			return false
		}
		b.WriteRune(rune(value))
		return true
	}
	b.WriteByte(byte(value))
	return true
}

func isDigit(c byte, base int) bool {
	if base == 8 {
		return c >= '0' && c <= '7'
	}
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// percentLiteral skips a %w(...), %q[...] or similar literal, honoring nested delimiters.
func (l *rubyLexer) percentLiteral() bool {
	i := l.pos + 1
	if i < len(l.src) && strings.IndexByte("qQwWiIrsx", l.src[i]) >= 0 {
		i++
	}
	if i >= len(l.src) {
		return false
	}
	opener := l.src[i]
	if isIdentStart(opener) || opener >= '0' && opener <= '9' || strings.IndexByte(" \t\r\n=", opener) >= 0 {
		return false
	}
	closer := opener
	if pair := strings.IndexByte("([{<", opener); pair >= 0 {
		closer = ")]}>"[pair]
	}
	depth := 0
	for i++; i < len(l.src); i++ {
		switch c := l.src[i]; {
		case c == '\\':
			i++
		case c == closer && depth == 0:
			l.pos = i + 1
			return true
		case c == closer:
			depth--
		case c == opener:
			depth++
		}
	}
	l.pos = len(l.src)
	return true
}

// regex skips a /.../ literal and its flags, with escapes and character classes.
func (l *rubyLexer) regex() {
	class := false
	for i := l.pos + 1; i < len(l.src); i++ {
		switch c := l.src[i]; {
		case c == '\\':
			i++
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			i++
			for i < len(l.src) && isIdentStart(l.src[i]) {
				i++
			}
			l.pos = i
			return
		}
	}
	l.pos = len(l.src)
}

// heredoc reads a <<ID, <<-ID or <<~ID opener where an operand can start and queues its
// body to be skipped.
func (l *rubyLexer) heredoc() bool {
	rest := l.src[l.pos:]
	if len(rest) < 3 || rest[1] != '<' {
		return false
	}
	i := 2
	if rest[i] == '-' || rest[i] == '~' {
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
	case i < len(rest) && isIdentStart(rest[i]):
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
	parenthesized := len(rest) > 0 && rest[0].kind == tokenOpen && rest[0].text == "("
	if parenthesized {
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
			// Ruby accepts a trailing comma before the closing parenthesis.
			if rest[0].kind != tokenComma || len(rest) == 1 && !parenthesized {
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
