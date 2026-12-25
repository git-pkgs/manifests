package rebar

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseErlangTerms(t *testing.T) {
	src := `%% comment
{a, 'quoted atom', "str" " joined", <<"bin", "ary"/utf8>>, <<>>, $x, $\n}.
[1, -2, 3.5e-2, 16#ff, 1_000 | [tail]]. % trailing comment
#{key => [x], <<"k">> := "v"}.
"esc\"aped\tvalue".
`
	terms, err := parseErlangTerms(src)
	if err != nil {
		t.Fatal(err)
	}
	atom := func(v string) erlTerm { return erlTerm{kind: termAtom, value: v} }
	str := func(v string) erlTerm { return erlTerm{kind: termString, value: v} }
	num := func(v string) erlTerm { return erlTerm{kind: termNumber, value: v} }
	want := []erlTerm{
		{kind: termTuple, items: []erlTerm{
			atom("a"), atom("quoted atom"), str("str joined"), str("binary"), str(""), num("x"), num("\n"),
		}},
		{kind: termList, items: []erlTerm{num("1"), num("-2"), num("3.5e-2"), num("16#ff"), num("1_000"), atom("tail")}},
		{kind: termMap, items: []erlTerm{atom("key"), {kind: termList, items: []erlTerm{atom("x")}}, str("k"), str("v")}},
		str("esc\"aped\tvalue"),
	}
	if !reflect.DeepEqual(terms, want) {
		t.Errorf("terms = %+v", terms)
	}
}

func TestParseErlangTermsErrors(t *testing.T) {
	for _, src := range []string{
		"{a, b}",
		"{a, b",
		"[a b].",
		`"unterminated.`,
		"#{a}.",
		"<<1 2>>.",
		"{a, ?MACRO}.",
	} {
		if _, err := parseErlangTerms(src); err == nil {
			t.Errorf("parseErlangTerms(%q) succeeded", src)
		}
	}
}

func TestProperty(t *testing.T) {
	terms, err := parseErlangTerms(`[{vsn, "1.0"}, {vsn, "a", "b"}, other].`)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := property(terms[0], "vsn"); !ok || value.value != "1.0" {
		t.Errorf("property = %+v, %v", value, ok)
	}
	if _, ok := property(terms[0], "missing"); ok {
		t.Error("missing property found")
	}
	if _, ok := property(erlTerm{kind: termAtom}, "vsn"); ok {
		t.Error("property of a non-list found")
	}
}

func TestParseErlangTermsDepthLimit(t *testing.T) {
	nested := func(depth int) string {
		return strings.Repeat("[", depth) + strings.Repeat("]", depth) + "."
	}
	if _, err := parseErlangTerms(nested(maxTermDepth)); err != nil {
		t.Errorf("depth %d: %v", maxTermDepth, err)
	}
	for _, src := range []string{
		nested(maxTermDepth + 1),
		strings.Repeat("{", 1_000_000),
		"{deps, " + strings.Repeat("<<", 1_000) + ">>}.",
		strings.Repeat("#{a => ", 1_000) + "b}.",
	} {
		if _, err := parseErlangTerms(src); err == nil || !strings.Contains(err.Error(), "nested deeper") {
			t.Errorf("parseErlangTerms(%.20q...) error = %v", src, err)
		}
	}
}
