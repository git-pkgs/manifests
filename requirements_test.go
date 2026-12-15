package manifests

import (
	"slices"
	"testing"
)

func TestDeclaredRequirements(t *testing.T) {
	for _, tc := range []struct {
		file, input string
		want        []Requirement
	}{
		{"package.json", `{"engines":{"npm":"10.x","node":" >=20 "},"packageManager":"pnpm@9.1.0"}`, []Requirement{
			{Kind: "runtime", Name: "node", Constraint: " >=20 "},
			{Kind: "package-manager", Name: "npm", Constraint: "10.x"},
			{Kind: "package-manager", Name: "pnpm", Constraint: "9.1.0"},
		}},
		{"package.json", `{"engines":{"node":""}}`, []Requirement{{Kind: "runtime", Name: "node"}}},
		{"package.json", `{"engines":["node"],"packageManager":false}`, nil},
		{"go.mod", "module example.org/app\ngo 1.27 // minimum\ntoolchain go1.27.3\n", []Requirement{
			{Kind: "runtime", Name: "go", Constraint: "1.27"},
			{Kind: "toolchain", Name: "go", Constraint: "go1.27.3"},
		}},
		{"pyproject.toml", "[project]\nrequires-python = '>=3.9, <4'", []Requirement{{Kind: "runtime", Name: "python", Constraint: ">=3.9, <4"}}},
		{"setup.cfg", "[options]\npython_requires = >=3.11", []Requirement{{Kind: "runtime", Name: "python", Constraint: ">=3.11"}}},
		{"Cargo.toml", "[package]\nrust-version='1.70'\nedition='2021'", []Requirement{
			{Kind: "runtime", Name: "rust", Constraint: "1.70"},
			{Kind: "edition", Name: "rust", Constraint: "2021"},
		}},
		{"Cargo.toml", "[package]\nedition.workspace=true", nil},
		{"app.gemspec", "# s.required_ruby_version = 'bad'\ns.required_ruby_version = '>= 3.1'", []Requirement{{Kind: "runtime", Name: "ruby", Constraint: ">= 3.1"}}},
		{"package.json", `{"packageManager":""}`, nil},
		{"package.json", `{"packageManager":"@9"}`, nil},
		{"app.gemspec", `s.required_ruby_version = ">= 2.7", "< 4"`, []Requirement{{Kind: "runtime", Name: "ruby", Constraint: ">= 2.7, < 4"}}},
		{"app.gemspec", `s.required_ruby_version = ['>= 2.7', '< 4']`, []Requirement{{Kind: "runtime", Name: "ruby", Constraint: ">= 2.7, < 4"}}},
		{"app.gemspec", `s.required_ruby_version = Gem::Requirement.new(">= 2.7")`, []Requirement{{Kind: "runtime", Name: "ruby", Constraint: ">= 2.7"}}},
		{"composer.json", `{"require":{"php":">=8"}}`, nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			got, err := Parse(tc.file, []byte(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Requirements, tc.want) {
				t.Fatalf("got %#v, want %#v", got.Requirements, tc.want)
			}
		})
	}
}

func TestRequirementsPreservePackageMetadata(t *testing.T) {
	got, err := Parse("package.json", []byte(`{
 "name":"app","version":"1.0.0","license":"MIT",
 "engines":{"node":">=20"},"dependencies":{"lodash":"^4.17.21"},
 "scripts":{"postinstall":"echo installed"}
 }`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "app" || got.Version != "1.0.0" || !slices.Equal(got.Licenses, []string{"MIT"}) ||
		len(got.Dependencies) != 1 || got.Dependencies[0].Name != "lodash" ||
		!slices.Equal(got.Scripts["postinstall"], []string{"echo installed"}) ||
		!slices.Equal(got.Requirements, []Requirement{{Kind: "runtime", Name: "node", Constraint: ">=20"}}) {
		t.Fatalf("unexpected parse result: %+v", got)
	}
}
