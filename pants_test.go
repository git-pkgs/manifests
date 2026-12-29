package manifests

import (
	"errors"
	"slices"
	"testing"
)

func TestPants(t *testing.T) {
	if eco, kind, ok := Identify("src/pants.toml"); !ok || eco != "pypi" || kind != Manifest {
		t.Fatalf("Identify(pants.toml) = %q, %q, %t", eco, kind, ok)
	}
	result := parseFixture(t, "testdata/pypi/pants.toml", "src/pants.toml")
	want := []Requirement{{Kind: RequirementToolchain, Name: "pants", Constraint: "2.30.0"}}
	if !slices.Equal(result.Requirements, want) {
		t.Errorf("requirements = %+v, want %+v", result.Requirements, want)
	}
	assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
		{"company-plugin", ">=2,<4", Build, "pkg:pypi/company-plugin", []string{"reports"}, "python_version >= '3.10'"},
		{"local", "", Build, "", nil, ""},
		{"external", "", Build, "", nil, ""},
		{"ci", "", Build, "", nil, ""},
	})
	if len(result.Declarations) != 4 || len(result.Dependencies) != 4 {
		t.Fatalf("got %d declarations and %d dependencies", len(result.Declarations), len(result.Dependencies))
	}
	first := result.Declarations[0]
	if first.Location != "GLOBAL/plugins/company-plugin" || first.Scope != Build || !first.Direct ||
		first.Requirement != "company-plugin[reports]>=2,<4; python_version >= '3.10'" {
		t.Errorf("plugin declaration = %+v", first)
	}
	for i, source := range []Source{
		{Kind: SourcePath, Value: "/build/local.whl"},
		{Kind: SourceURL, Value: "https://example.org/extra.whl"},
		{Kind: SourceGit, Value: "git+https://example.org/ci.git@main"},
	} {
		dep, dec := result.Dependencies[i+1], result.Declarations[i+1]
		if dep.Source != source || !dep.NoPURL || dec.Source != source || !dec.NoPURL || dec.PURL != "" {
			t.Errorf("direct plugin = %+v, %+v, want source %+v", dep, dec, source)
		}
	}
}

func TestPantsPluginOptions(t *testing.T) {
	result := parsePython(t, "pants.toml", `[GLOBAL]
plugins.add = ["my_plugin==1.2"]
plugins.remove = ["old-plugin"]
backend_packages.add = ["my_plugin.backend"]
`)
	assertPythonRequirements(t, result.Dependencies, []pythonRequirement{
		{"my_plugin", "==1.2", Build, "pkg:pypi/my-plugin", nil, ""},
	})
	if len(result.Declarations) != 1 || result.Declarations[0].Location != "GLOBAL/plugins/add/my-plugin" {
		t.Errorf("declarations = %+v", result.Declarations)
	}

	result = parsePython(t, "pants.toml", `[GLOBAL]
backend_packages = ["pants.backend.python", "local.backend"]
`)
	if len(result.Dependencies)+len(result.Requirements)+len(result.Declarations) != 0 {
		t.Errorf("backend modules are not packages: %+v", result)
	}
	_, err := Parse("src/pants.toml", []byte("[GLOBAL"))
	var parseErr *ParseError
	if !errors.As(err, &parseErr) || parseErr.Filename != "src/pants.toml" {
		t.Errorf("expected a parse error for src/pants.toml, got %v", err)
	}
}
