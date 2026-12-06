package clojure

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseEDN(t *testing.T) {
	src := `; comment
{:kw/name "str\"ing\n", sym [1 -2.5 +3 \a \newline nil true]
 :list (a b) :set #{x} #_ :discarded #_ #_ a b
 :tagged #inst "2024-01-01" :meta ^:private value
 "key" {}}`
	value, err := parseEDN(src)
	if err != nil {
		t.Fatal(err)
	}
	keyword := func(v string) ednValue { return ednValue{kind: ednKeyword, text: v} }
	symbol := func(v string) ednValue { return ednValue{kind: ednSymbol, text: v} }
	scalar := func(v string) ednValue { return ednValue{kind: ednScalar, text: v} }
	str := func(v string) ednValue { return ednValue{kind: ednString, text: v} }
	want := ednValue{kind: ednMap, items: []ednValue{
		keyword("kw/name"), str("str\"ing\n"),
		symbol("sym"), {kind: ednVector, items: []ednValue{
			scalar("1"), scalar("-2.5"), scalar("+3"), scalar("a"), scalar("newline"), symbol("nil"), symbol("true"),
		}},
		keyword("list"), {kind: ednList, items: []ednValue{symbol("a"), symbol("b")}},
		keyword("set"), {kind: ednSet, items: []ednValue{symbol("x")}},
		keyword("tagged"), str("2024-01-01"),
		keyword("meta"), symbol("value"),
		str("key"), {kind: ednMap},
	}}
	if !reflect.DeepEqual(value, want) {
		t.Errorf("value = %+v", value)
	}
	if got := value.str("kw/name"); got != "str\"ing\n" {
		t.Errorf("str = %q", got)
	}
	if _, ok := value.get("missing"); ok {
		t.Error("missing key found")
	}
}

func TestParseEDNErrors(t *testing.T) {
	for _, src := range []string{
		"",
		"{:a 1",
		"{:a}",
		"[1 2)",
		`"unterminated`,
		"{} {}",
		"#_",
		")",
		"#:mvn[1]",
		"#:{:a 1}",
		"#:mvn",
	} {
		if _, err := parseEDN(src); err == nil {
			t.Errorf("parseEDN(%q) succeeded", src)
		}
	}
}

func TestParseEDNDepthLimit(t *testing.T) {
	nested := func(depth int) string {
		return strings.Repeat("[", depth) + strings.Repeat("]", depth)
	}
	if _, err := parseEDN(nested(maxEDNDepth)); err != nil {
		t.Errorf("depth %d: %v", maxEDNDepth, err)
	}
	for _, src := range []string{
		nested(maxEDNDepth + 1),
		strings.Repeat("{", 1_000_000),
		strings.Repeat("#_", 1_000_000) + "a",
		strings.Repeat("^", 1_000_000) + "a",
		strings.Repeat("#tag ", 1_000) + "a",
	} {
		if _, err := parseEDN(src); err == nil || !strings.Contains(err.Error(), "nested deeper") {
			t.Errorf("parseEDN(%.20q...) error = %v", src, err)
		}
	}
}

func TestParseEDNNamespacedMap(t *testing.T) {
	value, err := parseEDN(`#:mvn{:version "1.11.1" :_/plain 1 :other/kept 2 sym 3 "str" 4}`)
	if err != nil {
		t.Fatal(err)
	}
	want := ednValue{kind: ednMap, items: []ednValue{
		{kind: ednKeyword, text: "mvn/version"}, {kind: ednString, text: "1.11.1"},
		{kind: ednKeyword, text: "plain"}, {kind: ednScalar, text: "1"},
		{kind: ednKeyword, text: "other/kept"}, {kind: ednScalar, text: "2"},
		{kind: ednSymbol, text: "mvn/sym"}, {kind: ednScalar, text: "3"},
		{kind: ednString, text: "str"}, {kind: ednScalar, text: "4"},
	}}
	if !reflect.DeepEqual(value, want) {
		t.Errorf("value = %+v", value)
	}
}

func TestParseEDNSymbolicValues(t *testing.T) {
	value, err := parseEDN(`[##Inf ##-Inf ##NaN :next]`)
	if err != nil {
		t.Fatal(err)
	}
	want := ednValue{kind: ednVector, items: []ednValue{
		{kind: ednScalar, text: "##Inf"}, {kind: ednScalar, text: "##-Inf"}, {kind: ednScalar, text: "##NaN"},
		{kind: ednKeyword, text: "next"},
	}}
	if !reflect.DeepEqual(value, want) {
		t.Errorf("value = %+v", value)
	}
}
