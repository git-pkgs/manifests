package npm

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parsePnpmWorkspace(t *testing.T, content []byte) *core.Result {
	t.Helper()
	res, err := (&pnpmWorkspaceParser{}).Parse("pnpm-workspace.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return res
}

func TestPnpmWorkspaceCatalogs(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-workspace.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res := parsePnpmWorkspace(t, content)

	decl := func(name, version, location string) core.Declaration {
		return core.Declaration{Name: name, Version: version, Scope: core.Runtime, Direct: true, Location: location}
	}
	want := []core.Declaration{
		decl("react", "^18.3.1", "catalog/react"),
		decl("react-dom", "^18.3.1", "catalog/react-dom"),
		decl("typescript", "^5.0.0", "catalog/typescript"),
		decl("@types/node", "20.11.5", "catalog/@types%2Fnode"),
		decl("lodash", "^4.17.21", "catalog/my-lodash"),
		decl("react", "^17.0.2", "catalogs/react17/react"),
		decl("react-dom", "^17.0.2", "catalogs/react17/react-dom"),
		decl("eslint", "~8.57.0", "catalogs/@legacy%2Ftools/eslint"),
	}
	if !reflect.DeepEqual(res.Declarations, want) {
		t.Errorf("declarations = %+v", res.Declarations)
	}
	if len(res.Dependencies) != 0 {
		t.Errorf("catalog entries should not widen Dependencies: %+v", res.Dependencies)
	}
}

func TestPnpmWorkspaceWithoutCatalog(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-workspace-no-catalog.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	if res := parsePnpmWorkspace(t, content); len(res.Declarations) != 0 {
		t.Errorf("declarations = %+v", res.Declarations)
	}
}

func TestPnpmWorkspaceCatalogsWithOverrides(t *testing.T) {
	res := parsePnpmWorkspace(t, []byte(`catalog:
  react: ^18.3.1
overrides:
  foo: 1.0.0
catalogs:
  default:
    react: ^18.2.0
`))
	want := []core.Declaration{
		{Name: "react", Version: "^18.3.1", Scope: core.Runtime, Direct: true, Location: "catalog/react"},
		{Name: "react", Version: "^18.2.0", Scope: core.Runtime, Direct: true, Location: "catalogs/default/react"},
	}
	if !reflect.DeepEqual(res.Declarations, want) {
		t.Errorf("declarations = %+v", res.Declarations)
	}
	if len(res.Replacements) != 1 || res.Replacements[0].Name != "foo" {
		t.Errorf("replacements = %+v", res.Replacements)
	}
}

func TestPnpmWorkspaceMalformedCatalogs(t *testing.T) {
	for _, content := range []string{"catalog: [react]\n", "catalogs: [not, a, map]\n", "catalog: ^1.0.0\n", "catalogs:\n  dev: [a]\n"} {
		if res := parsePnpmWorkspace(t, []byte(content)); len(res.Declarations) != 0 {
			t.Errorf("%q declarations = %+v", content, res.Declarations)
		}
	}
}
