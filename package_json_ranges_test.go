package manifests

import (
	"encoding/json"
	"strings"
	"testing"
)

func slice(t *testing.T, input string, r *SourceRange) string {
	t.Helper()
	if r == nil {
		t.Fatal("range is nil")
	}
	if r.Start < 0 || r.End > len(input) || r.Start > r.End {
		t.Fatalf("range %+v outside input of %d bytes", *r, len(input))
	}
	return input[r.Start:r.End]
}

func declarationAt(t *testing.T, res *ParseResult, location string) Declaration {
	t.Helper()
	for _, d := range res.Declarations {
		if d.Location == location {
			return d
		}
	}
	t.Fatalf("no declaration at %q in %+v", location, res.Declarations)
	return Declaration{}
}

func TestPackageJSONDeclarationRanges(t *testing.T) {
	// The description has a multibyte character and the lines end in CRLF, so
	// byte offsets differ from character and line-ending-normalised ones.
	input := "{\r\n" +
		"  \"description\": \"café ☕\",\r\n" +
		"  \"dependencies\": { \"react\": \"^18\" },\r\n" +
		"  \"peerDependencies\": { \"react\": \"^18\" }\r\n" +
		"}\r\n"

	res, err := Parse("package.json", []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	runtime := declarationAt(t, res, "dependencies/react")
	peer := declarationAt(t, res, "peerDependencies/react")

	for _, tc := range []struct {
		name string
		decl Declaration
		prev string
	}{{"dependencies", runtime, `"dependencies"`}, {"peerDependencies", peer, `"peerDependencies"`}} {
		if got := slice(t, input, tc.decl.NameRange); got != `"react"` {
			t.Errorf("%s NameRange = %q, want \"react\"", tc.name, got)
		}
		if got := slice(t, input, tc.decl.VersionRange); got != `"^18"` {
			t.Errorf("%s VersionRange = %q, want \"^18\"", tc.name, got)
		}
		// Each range must sit inside its own block, not at the first match.
		block := strings.Index(input, tc.prev)
		if tc.decl.NameRange.Start < block {
			t.Errorf("%s NameRange starts at %d, before its block at %d", tc.name, tc.decl.NameRange.Start, block)
		}
	}
	if runtime.VersionRange.Start >= peer.VersionRange.Start {
		t.Errorf("version ranges %+v and %+v are not in file order", *runtime.VersionRange, *peer.VersionRange)
	}
	if peer.VersionRange.Start != strings.LastIndex(input, `"^18"`) {
		t.Errorf("peer VersionRange starts at %d, want the second occurrence at %d", peer.VersionRange.Start, strings.LastIndex(input, `"^18"`))
	}
}

func TestPackageJSONRangesCoverLiteralsAsWritten(t *testing.T) {
	input := `{"dependencies":{"a\u0062":"1.0.0 \"x\"","alias":"npm:real@^2","n":3,"o":{"x":"1"}},"DevDependencies":{"d":"~1"}}`
	res, err := Parse("package.json", []byte(input))
	if err != nil {
		t.Fatal(err)
	}

	escaped := declarationAt(t, res, "dependencies/ab")
	if got := slice(t, input, escaped.NameRange); got != `"a\u0062"` {
		t.Errorf("escaped key range = %q, want the literal as written", got)
	}
	var decoded string
	if err := json.Unmarshal([]byte(slice(t, input, escaped.VersionRange)), &decoded); err != nil || decoded != `1.0.0 "x"` {
		t.Errorf("version literal decodes to %q, %v", decoded, err)
	}

	alias := declarationAt(t, res, "dependencies/alias")
	if alias.Name != "real" {
		t.Fatalf("alias Name = %q, want real", alias.Name)
	}
	if got := slice(t, input, alias.NameRange); got != `"alias"` {
		t.Errorf("alias NameRange = %q, want the key", got)
	}
	if got := slice(t, input, alias.VersionRange); got != `"npm:real@^2"` {
		t.Errorf("alias VersionRange = %q", got)
	}

	dev := declarationAt(t, res, "devDependencies/d")
	if got := slice(t, input, dev.VersionRange); got != `"~1"` {
		t.Errorf("mixed-case group VersionRange = %q, want \"~1\"", got)
	}
	for _, d := range res.Declarations {
		if d.Location == "dependencies/n" || d.Location == "dependencies/o" {
			t.Errorf("non-string value declared: %+v", d)
		}
	}
}

func TestPackageJSONRangesKeepLastDuplicate(t *testing.T) {
	input := `{"dependencies":{"a":"1"},"x":[{"dependencies":{}}],"dependencies":{"a":"2","a":"3"}}`
	res, err := Parse("package.json", []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	a := declarationAt(t, res, "dependencies/a")
	if a.Version != "3" || slice(t, input, a.VersionRange) != `"3"` {
		t.Errorf("Version = %q, range %q, want 3", a.Version, slice(t, input, a.VersionRange))
	}
}

func TestOtherManifestsHaveNoRanges(t *testing.T) {
	res, err := Parse("Cargo.toml", []byte("[package]\nname = \"x\"\nversion = \"1.0.0\"\n[dependencies]\nserde = \"1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Declarations {
		if d.NameRange != nil || d.VersionRange != nil {
			t.Errorf("Cargo.toml declaration has a range: %+v", d)
		}
	}
}
