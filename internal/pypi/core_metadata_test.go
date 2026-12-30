package pypi

import (
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestDistInfoMetadataMatch(t *testing.T) {
	for name, want := range map[string]bool{
		"example-1.0.0.dist-info/METADATA":                  true,
		"site-packages/jupyter-1.1.1.dist-info/METADATA":    true,
		`venv\Lib\site-packages\pkg-1.0.dist-info\METADATA`: true,
		"METADATA":                              false,
		"other/METADATA":                        false,
		".dist-info/METADATA":                   false,
		"example-1.0.0.dist-info/sub/METADATA":  false,
		"example-1.0.0.dist-info/METADATA.bak":  false,
		"example-1.0.0.dist-info/metadata":      false,
		"example-1.0.0.egg-info/METADATA":       false,
		"example-1.0.0.dist-info/PKG-INFO":      false,
		"example-1.0.0.dist-info/RECORD":        false,
		"example-1.0.0.dist-info/METADATA/file": false,
	} {
		if got := distInfoMetadataMatch(name); got != want {
			t.Errorf("distInfoMetadataMatch(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestParseCoreMetadataKeywords(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"", []string{}},
		{"   ", []string{}},
		{" , , ", []string{}},
		{"currency, conversion, exchange rate, 汇率", []string{"currency", "conversion", "exchange rate", "汇率"}},
		{"legacy sdist parser", []string{"legacy", "sdist", "parser"}},
		{"single", []string{"single"}},
	}
	for _, tc := range tests {
		got := parseCoreMetadataKeywords(tc.input, true)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseCoreMetadataKeywords(%q) = %#v, want %#v", tc.input, got, tc.want)
		}
	}
}

func TestUnfoldMultiline(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{name: "single line", lines: []string{" hello "}, want: "hello"},
		{name: "empty", lines: []string{"   "}, want: ""},
		{
			name:  "distutils 8-space indent with blank and nested code",
			lines: []string{" First", "        Second", "        ", "            code()"},
			want:  "First\nSecond\n\n    code()",
		},
		{
			name:  "two-space indent",
			lines: []string{" First", "  Second", "    Indented"},
			want:  "First\nSecond\n  Indented",
		},
		{
			name:  "tab indent",
			lines: []string{"", "\tLine 1", "\t\tLine 2"},
			want:  "Line 1\n\tLine 2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := unfoldMultiline(tc.lines); got != tc.want {
				t.Errorf("unfoldMultiline() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCoreMetadataDependencyScope(t *testing.T) {
	tests := []struct {
		marker string
		want   core.Scope
	}{
		{"", core.Runtime},
		{`python_version < "3.12"`, core.Runtime},
		{`extra == "test"`, core.Test},
		{`extra == 'tests'`, core.Test},
		{`'dev' == extra`, core.Development},
		{`extra == "lint"`, core.Development},
		{`extra == "docs"`, core.Optional},
		{`(extra == "test" or extra == "testing") and sys_platform != "win32"`, core.Test},
		{`extra == "test" or extra == "docs"`, core.Optional},
		{`extra == "a and b"`, core.Optional},
		{`python_version < "3.11" or extra == "compat"`, core.Runtime},
		{`extra != "minimal"`, core.Runtime},
	}
	for _, tc := range tests {
		if got := coreMetadataDependencyScope(tc.marker); got != tc.want {
			t.Errorf("coreMetadataDependencyScope(%q) = %q, want %q", tc.marker, got, tc.want)
		}
	}
}
