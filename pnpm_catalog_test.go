package manifests

import "testing"

func TestPnpmWorkspaceCatalogPURLs(t *testing.T) {
	result := parseFixture(t, "testdata/npm/pnpm-workspace.yaml", "pnpm-workspace.yaml")

	if result.Ecosystem != "npm" || result.Kind != Supplement {
		t.Errorf("ecosystem, kind = %s, %s", result.Ecosystem, result.Kind)
	}
	if len(result.Dependencies) != 0 {
		t.Errorf("dependencies = %+v, want none", result.Dependencies)
	}
	want := map[string]string{
		"catalog/react":                   "pkg:npm/react",
		"catalog/@types%2Fnode":           "pkg:npm/%40types/node",
		"catalog/my-lodash":               "pkg:npm/lodash",
		"catalogs/react17/react":          "pkg:npm/react",
		"catalogs/@legacy%2Ftools/eslint": "pkg:npm/eslint",
	}
	got := make(map[string]string)
	for _, declaration := range result.Declarations {
		got[declaration.Location] = declaration.PURL
		if declaration.Ecosystem != "npm" {
			t.Errorf("declaration ecosystem = %q: %+v", declaration.Ecosystem, declaration)
		}
	}
	for location, purl := range want {
		if got[location] != purl {
			t.Errorf("%s purl = %q, want %q", location, got[location], purl)
		}
	}
}
