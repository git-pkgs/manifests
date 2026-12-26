package npm

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// npmDeclarationRange holds where one dependency entry sits in package.json.
// version is nil when the value is not a string.
type npmDeclarationRange struct {
	name, version *core.SourceRange
}

var npmDependencyGroups = []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"}

// npmDeclarationRanges maps a declaration Location, such as
// "dependencies/react", to the positions of its key and string value. It
// returns nil when the document cannot be scanned. A key written twice keeps
// its last position, as the decoded value does.
func npmDeclarationRanges(content []byte) map[string]npmDeclarationRange {
	scan := &npmRangeScanner{content: content, dec: json.NewDecoder(bytes.NewReader(content))}
	if token, _, err := scan.next(); err != nil || token != json.Delim('{') {
		return nil
	}
	ranges := make(map[string]npmDeclarationRange)
	for scan.dec.More() {
		key, ok := scan.key()
		if !ok {
			return nil
		}
		group := ""
		for _, name := range npmDependencyGroups {
			// encoding/json matches field names without regard to case.
			if strings.EqualFold(key.text, name) {
				group = name
			}
		}
		if group == "" {
			if !scan.skipValue() {
				return nil
			}
			continue
		}
		if !scan.block(group, ranges) {
			return nil
		}
	}
	return ranges
}

type npmRangeScanner struct {
	content []byte
	dec     *json.Decoder
}

type npmKey struct {
	text string
	span core.SourceRange
}

// next reads one token and the span of its text. A string literal starts at
// the first quote after the previous token, so the span includes both quotes.
func (s *npmRangeScanner) next() (json.Token, core.SourceRange, error) {
	from := int(s.dec.InputOffset())
	token, err := s.dec.Token()
	if err != nil {
		return nil, core.SourceRange{}, err
	}
	end := int(s.dec.InputOffset())
	start := end
	if _, isString := token.(string); isString {
		start = from + bytes.IndexByte(s.content[from:end], '"')
	}
	return token, core.SourceRange{Start: start, End: end}, nil
}

func (s *npmRangeScanner) key() (npmKey, bool) {
	token, span, err := s.next()
	text, ok := token.(string)
	if err != nil || !ok {
		return npmKey{}, false
	}
	return npmKey{text: text, span: span}, true
}

// block reads one dependency block and records each key and string value.
func (s *npmRangeScanner) block(group string, ranges map[string]npmDeclarationRange) bool {
	token, _, err := s.next()
	if err != nil {
		return false
	}
	if token != json.Delim('{') {
		// A scalar holds no entries; an array has to be read to its end.
		return token != json.Delim('[') || s.skipRest()
	}
	for s.dec.More() {
		key, ok := s.key()
		if !ok {
			return false
		}
		name := key.span
		entry := npmDeclarationRange{name: &name}
		value, span, err := s.next()
		if err != nil {
			return false
		}
		switch value.(type) {
		case string:
			entry.version = &span
		case json.Delim:
			if !s.skipRest() {
				return false
			}
		}
		ranges[group+"/"+url.PathEscape(key.text)] = entry
	}
	_, _, err = s.next()
	return err == nil
}

// skipValue reads one whole value.
func (s *npmRangeScanner) skipValue() bool {
	token, _, err := s.next()
	if err != nil {
		return false
	}
	if token == json.Delim('{') || token == json.Delim('[') {
		return s.skipRest()
	}
	return true
}

// skipRest reads to the end of the object or array whose opening delimiter
// was just consumed.
func (s *npmRangeScanner) skipRest() bool {
	for depth := 1; depth > 0; {
		token, _, err := s.next()
		if err != nil {
			return false
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	return true
}
