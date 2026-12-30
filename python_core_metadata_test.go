package manifests

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPythonCoreMetadataIssueRepro(t *testing.T) {
	data := []byte("Metadata-Version: 2.1\nName: example\nVersion: 1.0.0\nSummary: Currency conversion\nRequires-Dist: requests>=2\n\nPackage documentation.\n")
	for _, name := range []string{"example-1.0.0.dist-info/METADATA", "example-1.0.0/PKG-INFO"} {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(name, data)
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", name, err)
			}
			if result.Ecosystem != "pypi" || result.Kind != Manifest {
				t.Fatalf("identified as %s %s, want pypi manifest", result.Ecosystem, result.Kind)
			}
			if result.Name != "example" || result.Version != "1.0.0" {
				t.Errorf("identity = %q %q, want example 1.0.0", result.Name, result.Version)
			}
			assertMetadata(t, result.Metadata, Metadata{
				Summary:     stringPointer("Currency conversion"),
				Description: stringPointer("Package documentation.\n"),
			})
			assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
				{"requests", ">=2", Runtime, "pkg:pypi/requests", nil, ""},
			})
			wantDecl := []Declaration{{
				Name:        "requests",
				Version:     ">=2",
				Scope:       Runtime,
				Direct:      true,
				PURL:        "pkg:pypi/requests",
				Ecosystem:   "pypi",
				Location:    "requires-dist/requests",
				Requirement: "requests>=2",
			}}
			if !reflect.DeepEqual(result.Declarations, wantDecl) {
				t.Errorf("declarations =\n%+v\nwant\n%+v", result.Declarations, wantDecl)
			}
		})
	}
}

func TestPythonCoreMetadataWheelFixture(t *testing.T) {
	result := parseMetadataFixture(
		t,
		"testdata/pypi/core-metadata/example-1.0.0.dist-info/METADATA",
		"site-packages/example-1.0.0.dist-info/METADATA",
	)

	if result.Ecosystem != "pypi" || result.Kind != Manifest {
		t.Fatalf("identified as %s %s, want pypi manifest", result.Ecosystem, result.Kind)
	}
	if result.Name != "example-currency" || result.Version != "1.0.0" {
		t.Errorf("identity = %q %q", result.Name, result.Version)
	}
	if !reflect.DeepEqual(result.Licenses, []string{"MIT", "License :: OSI Approved :: MIT License"}) {
		t.Errorf("licenses = %v", result.Licenses)
	}
	if result.LicenseFile != "LICENSE" {
		t.Errorf("license file = %q, want LICENSE", result.LicenseFile)
	}
	wantReq := []Requirement{{Kind: RequirementRuntime, Name: "python", Constraint: ">=3.10"}}
	if !reflect.DeepEqual(result.Requirements, wantReq) {
		t.Errorf("requirements = %+v, want %+v", result.Requirements, wantReq)
	}

	assertMetadata(t, result.Metadata, Metadata{
		Summary:                stringPointer("Currency conversion for Python — 汇率转换"),
		Description:            stringPointer("# Example Currency\n\nConverts between currencies (¥, €, $).\n\n    convert(100, \"USD\", \"EUR\")\n"),
		DescriptionContentType: stringPointer("text/markdown; charset=UTF-8"),
		Keywords:               []string{"currency", "conversion", "exchange rate", "汇率"},
		Homepage:               stringPointer("https://example.test/currency"),
		Links: []Link{
			{Label: "Documentation", URL: "https://docs.example.test/currency"},
			{Label: "Source", URL: "https://github.com/example/currency"},
			{Label: "Bug Tracker", URL: "https://github.com/example/currency/issues"},
			{Label: "Changelog", URL: "https://example.test/currency/changelog"},
		},
	})

	assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
		{"requests", ">=2.31", Runtime, "pkg:pypi/requests", nil, ""},
		{"urllib3", ">=2.0", Runtime, "pkg:pypi/urllib3", []string{"secure", "socks"}, "python_version < '3.12'"},
		{"charset-normalizer", ">=3.0", Runtime, "pkg:pypi/charset-normalizer", nil, "sys_platform != 'win32'"},
		{"numpy", ">=1.26", Runtime, "pkg:pypi/numpy", nil, "python_version >= '3.12'"},
		{"numpy", ">=1.21,<1.26", Runtime, "pkg:pypi/numpy", nil, "python_version < '3.12'"},
		{"pytest", ">=8", Test, "pkg:pypi/pytest", []string{"testing"}, `extra == "test"`},
		{"ruff", ">=0.4", Development, "pkg:pypi/ruff", nil, `extra == "dev"`},
		{"PySocks", ">=1.7", Optional, "pkg:pypi/pysocks", nil, "extra == 'socks'"},
		{"pywin32", ">=300", Optional, "pkg:pypi/pywin32", nil, `sys_platform == "win32" and extra == "windows"`},
		{"helper", "", Runtime, "pkg:pypi/helper", nil, "python_version >= '3.10'"},
	})

	wantLocations := []string{
		"requires-dist/requests",
		"requires-dist/urllib3",
		"requires-dist/charset-normalizer",
		"requires-dist/numpy",
		"requires-dist/numpy/2",
		"requires-dist/pytest",
		"requires-dist/ruff",
		"requires-dist/pysocks",
		"requires-dist/pywin32",
		"requires-dist/helper",
	}
	if len(result.Declarations) != len(wantLocations) {
		t.Fatalf("declarations len = %d, want %d", len(result.Declarations), len(wantLocations))
	}
	for i, decl := range result.Declarations {
		if decl.Location != wantLocations[i] {
			t.Errorf("declaration[%d].Location = %q, want %q", i, decl.Location, wantLocations[i])
		}
	}
	if got := result.Declarations[9].Requirement; got != "helper @ https://example.test/helper-1.0.whl ; python_version >= '3.10'" {
		t.Errorf("direct ref requirement = %q", got)
	}
}

func TestPythonCoreMetadataLegacyPKGInfo(t *testing.T) {
	content, err := os.ReadFile("testdata/pypi/core-metadata/legacy-0.9.0/PKG-INFO")
	if err != nil {
		t.Fatal(err)
	}
	for _, filename := range []string{"legacy-0.9.0/PKG-INFO", "PKG-INFO", "legacy.egg-info/PKG-INFO"} {
		t.Run(filename, func(t *testing.T) {
			result, err := Parse(filename, content)
			if err != nil {
				t.Fatal(err)
			}
			if result.Ecosystem != "pypi" || result.Kind != Manifest {
				t.Fatalf("identified as %s %s", result.Ecosystem, result.Kind)
			}
			if result.Name != "legacy-pkg" || result.Version != "0.9.0" {
				t.Errorf("identity = %q %q", result.Name, result.Version)
			}
			if !reflect.DeepEqual(result.Licenses, []string{"BSD-3-Clause"}) {
				t.Errorf("licenses = %v", result.Licenses)
			}
			wantReq := []Requirement{{Kind: RequirementRuntime, Name: "python", Constraint: ">=3.8"}}
			if !reflect.DeepEqual(result.Requirements, wantReq) {
				t.Errorf("requirements = %+v", result.Requirements)
			}
			assertMetadata(t, result.Metadata, Metadata{
				Summary:     stringPointer("Legacy sdist package"),
				Description: stringPointer("First line of legacy description.\nSecond line with Unicode: café.\n    indented_code()\nFinal line."),
				Keywords:    []string{"legacy", "sdist", "parser"},
				Homepage:    stringPointer("https://legacy.example.test"),
			})
			assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
				{"six", ">=1.16", Runtime, "pkg:pypi/six", nil, ""},
				{"pytest", ">=7", Test, "pkg:pypi/pytest", nil, "extra == 'test'"},
			})
		})
	}
}

func TestPythonCoreMetadataPathsAndNonMatches(t *testing.T) {
	matched := []string{
		"example-1.0.0.dist-info/METADATA",
		"site-packages/jupyter-1.1.1.dist-info/METADATA",
		`venv\Lib\site-packages\pkg-1.0.dist-info\METADATA`,
		"PKG-INFO",
		"example-1.0.0/PKG-INFO",
		"example.egg-info/PKG-INFO",
	}
	for _, filename := range matched {
		eco, kind, ok := Identify(filename)
		if !ok || eco != "pypi" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v; want pypi manifest true", filename, eco, kind, ok)
		}
	}

	unmatched := []string{
		"METADATA",
		"other/METADATA",
		".dist-info/METADATA",
		"example-1.0.0.dist-info/sub/METADATA",
		"example-1.0.0.dist-info/METADATA.bak",
		"example-1.0.0.dist-info/metadata",
		"my-PKG-INFO",
		"PKG-INFO.bak",
	}
	for _, filename := range unmatched {
		if eco, kind, ok := Identify(filename); ok {
			t.Errorf("Identify(%q) = %q, %q, true; want false", filename, eco, kind)
		}
	}
}

func TestPythonCoreMetadataOptionalAbsentEmptyAndEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantMeta Metadata
		wantReqs []Requirement
	}{
		{
			name:     "minimal headers only",
			content:  "Metadata-Version: 2.1\nName: minimal\nVersion: 0.1.0\n",
			wantMeta: Metadata{},
		},
		{
			name:     "trailing blank line without body leaves description absent",
			content:  "Metadata-Version: 2.1\nName: minimal\nVersion: 0.1.0\n\n",
			wantMeta: Metadata{},
		},
		{
			name: "explicitly empty optional headers",
			content: strings.Join([]string{
				"Metadata-Version: 2.1",
				"Name: empty-fields",
				"Version: 0.1.0",
				"Summary:",
				"Home-page:   ",
				"Keywords:   ",
				"Description-Content-Type:",
				"Description:",
				"Requires-Python:",
				"",
			}, "\n"),
			wantMeta: Metadata{
				Summary:                stringPointer(""),
				Description:            stringPointer(""),
				DescriptionContentType: stringPointer(""),
				Keywords:               []string{},
				Homepage:               stringPointer(""),
			},
			wantReqs: []Requirement{{Kind: RequirementRuntime, Name: "python", Constraint: ""}},
		},
		{
			name: "case-insensitive headers and UTF-8 BOM",
			content: "\xef\xbb\xbfmetadata-version: 2.1\n" +
				"name: case-test\n" +
				"version: 1.0.0\n" +
				"summary: Folded\n\twith tab\n" +
				"home-page: https://example.test\n" +
				"project-url: Docs, https://docs.example.test\n" +
				"project-url: BrokenNoComma\n" +
				"project-url: EmptyURL,   \n" +
				"description-content-type: text/x-rst\n" +
				"\nBody text.\n",
			wantMeta: Metadata{
				Summary:                stringPointer("Folded with tab"),
				Description:            stringPointer("Body text.\n"),
				DescriptionContentType: stringPointer("text/x-rst"),
				Homepage:               stringPointer("https://example.test"),
				Links:                  []Link{{Label: "Docs", URL: "https://docs.example.test"}},
			},
		},
		{
			name: "body takes precedence over legacy Description header",
			content: "Metadata-Version: 2.1\n" +
				"Name: both\n" +
				"Version: 1.0.0\n" +
				"Description: Header text\n" +
				"\nBody text.\n",
			wantMeta: Metadata{
				Description: stringPointer("Body text.\n"),
			},
		},
		{
			name: "multiline Description header starting on continuation line",
			content: "Metadata-Version: 1.2\n" +
				"Name: cont\n" +
				"Version: 1.0.0\n" +
				"Description:\n" +
				"        Line one\n" +
				"        \n" +
				"            indented()\n" +
				"        Line two\n",
			wantMeta: Metadata{
				Description: stringPointer("Line one\n\n    indented()\nLine two"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Parse("pkg-1.0.0.dist-info/METADATA", []byte(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			assertMetadata(t, result.Metadata, tc.wantMeta)
			if !reflect.DeepEqual(result.Requirements, tc.wantReqs) {
				t.Errorf("requirements = %+v, want %+v", result.Requirements, tc.wantReqs)
			}
		})
	}
}

func TestPythonCoreMetadataCRLFAndMultilineLicense(t *testing.T) {
	lf, err := os.ReadFile("testdata/pypi/core-metadata/example-1.0.0.dist-info/METADATA")
	if err != nil {
		t.Fatal(err)
	}
	want, err := Parse("example-1.0.0.dist-info/METADATA", lf)
	if err != nil {
		t.Fatal(err)
	}
	crlf := []byte(strings.ReplaceAll(string(lf), "\n", "\r\n"))
	got, err := Parse("example-1.0.0.dist-info/METADATA", crlf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CRLF result differs from LF result")
	}

	// Multiline License header with whitespace-only continuation lines must not end headers early.
	multilineLicense := "Metadata-Version: 2.3\n" +
		"Name: bsd-pkg\n" +
		"Version: 1.0.0\n" +
		"License: BSD License\n" +
		"        \n" +
		"        All rights reserved.\n" +
		"Requires-Dist: click>=8\n" +
		"\nLong body.\n"
	res, err := Parse("bsd_pkg-1.0.0.dist-info/METADATA", []byte(multilineLicense))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dependencies) != 1 || res.Dependencies[0].Name != "click" {
		t.Errorf("dependencies = %+v, want click after multiline License header", res.Dependencies)
	}
	if len(res.Licenses) != 1 || res.Licenses[0] != "BSD License\n\nAll rights reserved." {
		t.Errorf("licenses = %q", res.Licenses)
	}
	assertMetadata(t, res.Metadata, Metadata{
		Description: stringPointer("Long body.\n"),
	})
}

func TestPythonCoreMetadataMarkerScopes(t *testing.T) {
	content := strings.Join([]string{
		"Metadata-Version: 2.1",
		"Name: scope-test",
		"Version: 1.0.0",
		`Requires-Dist: core-dep>=1`,
		`Requires-Dist: py-dep>=1; python_version < "3.12"`,
		`Requires-Dist: test-dep>=1; extra == "test"`,
		`Requires-Dist: dev-dep>=1; 'dev' == extra`,
		`Requires-Dist: lint-dep>=1; (python_version >= "3.10") and extra == "lint"`,
		`Requires-Dist: opt-dep>=1; extra == "docs" or extra == "all"`,
		`Requires-Dist: mixed-or>=1; python_version < "3.11" or extra == "compat"`,
		`Requires-Dist: negated>=1; extra != "minimal"`,
		"",
	}, "\n")
	result, err := Parse("scope_test-1.0.0.dist-info/METADATA", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
		{"core-dep", ">=1", Runtime, "pkg:pypi/core-dep", nil, ""},
		{"py-dep", ">=1", Runtime, "pkg:pypi/py-dep", nil, `python_version < "3.12"`},
		{"test-dep", ">=1", Test, "pkg:pypi/test-dep", nil, `extra == "test"`},
		{"dev-dep", ">=1", Development, "pkg:pypi/dev-dep", nil, `'dev' == extra`},
		{"lint-dep", ">=1", Development, "pkg:pypi/lint-dep", nil, `(python_version >= "3.10") and extra == "lint"`},
		{"opt-dep", ">=1", Optional, "pkg:pypi/opt-dep", nil, `extra == "docs" or extra == "all"`},
		{"mixed-or", ">=1", Runtime, "pkg:pypi/mixed-or", nil, `python_version < "3.11" or extra == "compat"`},
		{"negated", ">=1", Runtime, "pkg:pypi/negated", nil, `extra != "minimal"`},
	})
}

func TestPythonCoreMetadataPureBytes(t *testing.T) {
	content := []byte("Metadata-Version: 2.4\nName: pure\nVersion: 1.0.0\nLicense-File: missing/LICENSE\nRequires-Dist: requests>=2\n")
	withoutRoot, err := Parse("pure-1.0.0.dist-info/METADATA", content)
	if err != nil {
		t.Fatal(err)
	}
	withRoot, err := Parse("pure-1.0.0.dist-info/METADATA", content, Options{FSRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(withRoot, withoutRoot) {
		t.Errorf("Parse with FSRoot differed from pure-byte Parse")
	}
	if withRoot.LicenseFile != "missing/LICENSE" {
		t.Errorf("LicenseFile = %q, want missing/LICENSE", withRoot.LicenseFile)
	}
}

func TestCoreMetadataNestedMarkerLimit(t *testing.T) {
	for _, tc := range []struct {
		depth int
		want  Scope
	}{{64, Test}, {80000, Runtime}} {
		marker := strings.Repeat("(", tc.depth) + "extra == \"test\"" + strings.Repeat(")", tc.depth)
		result, err := Parse("PKG-INFO", []byte("Name: old\nRequires-Dist: a; "+marker+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Dependencies) != 1 || result.Dependencies[0].Scope != tc.want {
			t.Errorf("depth %d: expected one dependency with scope %v", tc.depth, tc.want)
		}
	}
}

func TestCoreMetadataNestedLogicalMarkers(t *testing.T) {
	for _, op := range []string{"or", "and"} {
		for _, tc := range []struct {
			depth int
			want  Scope
		}{{32, Test}, {33, Runtime}} {
			marker := strings.Repeat(`(extra == "test" `+op+" ", tc.depth) + `extra == "test"` + strings.Repeat(")", tc.depth)
			result, err := Parse("PKG-INFO", []byte("Name: old\nRequires-Dist: a; "+marker+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 1 || result.Dependencies[0].Scope != tc.want {
				t.Errorf("%s depth %d: expected one dependency with scope %v", op, tc.depth, tc.want)
			}
		}
	}
}

func TestCoreMetadataMixedMarkerLimit(t *testing.T) {
	for _, tc := range []struct {
		depth int
		want  Scope
	}{{16, Test}, {17, Runtime}} {
		// Each group consumes three pairs of parentheses and one logical level.
		marker := strings.Repeat(`(((extra == "test" or `, tc.depth) + `extra == "test"` + strings.Repeat(")))", tc.depth)
		result, err := Parse("PKG-INFO", []byte("Name: old\nRequires-Dist: a; "+marker+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Dependencies) != 1 || result.Dependencies[0].Scope != tc.want {
			t.Errorf("depth %d: expected scope %v", tc.depth, tc.want)
		}
	}
}

func TestCoreMetadataLegacyUnknownFields(t *testing.T) {
	data := "Name: old\nSummary: UNKNOWN\nHome-page: UNKNOWN\nLicense: UNKNOWN\nDescription: UNKNOWN\n"
	result, err := Parse("PKG-INFO", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	assertMetadata(t, result.Metadata, Metadata{})
	if len(result.Licenses) > 0 {
		t.Errorf("licenses: %q", result.Licenses)
	}
}

func TestCoreMetadataUnmarkedBody(t *testing.T) {
	const body = "Usage notes follow\nRequires-Dist: example>=1\n"
	result, err := Parse("PKG-INFO", []byte("Metadata-Version: 1.0\nName: old\nVersion: 1.0\nDescription: Intro\n"+body))
	if err != nil {
		t.Fatal(err)
	}
	assertMetadata(t, result.Metadata, Metadata{Description: stringPointer(body)})
	if len(result.Dependencies) != 0 || len(result.Declarations) != 0 {
		t.Error("parsed a dependency from the description")
	}
}

func TestCoreMetadataDescriptionFallback(t *testing.T) {
	for _, body := range []string{"UNKNOWN\n\n\n", " \n\n"} {
		result, err := Parse("PKG-INFO", []byte("Description: first\n       |second\n       |\n       |    code\n\n"+body))
		if err != nil {
			t.Fatal(err)
		}
		assertMetadata(t, result.Metadata, Metadata{Description: stringPointer("first\nsecond\n\n    code")})
	}
}

func TestCoreMetadataModernKeyword(t *testing.T) {
	result, err := Parse("PKG-INFO", []byte("Metadata-Version: 2.4\nKeywords: exchange rate\n"))
	if err != nil {
		t.Fatal(err)
	}
	assertMetadata(t, result.Metadata, Metadata{Keywords: []string{"exchange rate"}})
}

func TestCoreMetadataDefaultInstallMarkers(t *testing.T) {
	for _, marker := range []string{
		`extra == ""`,
		`extra == "" or extra == "test"`,
		`python_version >= "3"or sys_platform == "win32" and extra == "dev"`,
		`extra == 'test'or'3' == python_version`,
	} {
		result, err := Parse("PKG-INFO", []byte("Requires-Dist: dep; "+marker+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Dependencies) != 1 || result.Dependencies[0].Scope != Runtime {
			t.Errorf("expected runtime for %s", marker)
		}
	}
}
