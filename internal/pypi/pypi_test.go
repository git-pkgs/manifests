package pypi

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

// parseFixture reads a fixture file, parses it, checks the dep count, and returns
// a map of dependency name to Dependency for further assertions.
func parseFixture(t *testing.T, fixturePath string, filename string, p core.Parser, wantCount int) map[string]core.Dependency {
	t.Helper()
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := p.Parse(filename, content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(res.Dependencies) != wantCount {
		t.Fatalf("expected %d dependencies, got %d", wantCount, len(res.Dependencies))
	}
	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}
	return depMap
}

// verifyVersions checks that each expected name/version pair exists in the dep map.
func verifyVersions(t *testing.T, depMap map[string]core.Dependency, expected map[string]string) {
	t.Helper()
	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestRequirementsTxt(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/requirements.txt", "requirements.txt", &requirementsTxtParser{}, 10)
	verifyVersions(t, depMap, map[string]string{
		"Flask":          "== 0.8",
		"zope.component": "==4.2.2",
		"scikit-learn":   "==0.16.1",
		"Beaker":         ">=1.6.5",
		"certifi":        "==0.0.8",
		"chardet":        "==1.0.1",
		"distribute":     "==0.6.24",
		"gunicorn":       "==0.14.2",
		"requests":       "==0.11.1",
		"Django":         "== 2.0beta1",
	})

	// Verify comment was filtered out
	if _, ok := depMap["Jinja2"]; ok {
		t.Error("commented Jinja2 should not be included")
	}
}

func TestRequirementsDeclarations(t *testing.T) {
	content := []byte("Django_Rest.Framework[api]==1.0 ; python_version >= \"3.10\"\n" +
		"django-rest-framework>=2.0\n")

	result, err := (&requirementsTxtParser{}).Parse("requirements.txt", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := map[string]struct {
		name    string
		version string
	}{
		"requirements/django-rest-framework":   {"Django_Rest.Framework", "==1.0"},
		"requirements/django-rest-framework/2": {"django-rest-framework", ">=2.0"},
	}
	if len(result.Declarations) != len(want) {
		t.Fatalf("Declarations has %d entries, want %d: %+v", len(result.Declarations), len(want), result.Declarations)
	}
	for _, declaration := range result.Declarations {
		expected, ok := want[declaration.Location]
		if !ok {
			t.Errorf("unexpected declaration at %q: %+v", declaration.Location, declaration)
			continue
		}
		if declaration.Name != expected.name || declaration.Version != expected.version || declaration.Scope != core.Runtime {
			t.Errorf("declaration at %q = %+v, want name %q and version %q",
				declaration.Location, declaration, expected.name, expected.version)
		}
	}
	if got := result.Dependencies[0].Version; got != "==1.0" {
		t.Errorf("dependency version = %q, want marker-free version", got)
	}
}

func TestPipfile(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/Pipfile")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pipfileParser{}
	res, err := parser.Parse("Pipfile", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 7 {
		t.Fatalf("expected 7 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 7 packages with versions and scopes
	expected := []struct {
		name    string
		version string
		scope   core.Scope
	}{
		{"pinax", "*", core.Runtime},
		{"a-local-dep", "*", core.Runtime},
		{"urllib3", "*", core.Runtime},
		{"requests", "*", core.Runtime},
		{"Django", ">1.10", core.Runtime},
		{"another-local-dep", "*", core.Development},
		{"nose", "*", core.Development},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.Scope, exp.scope)
		}
	}
}

func TestPipfileLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/Pipfile.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pipfileLockParser{}
	res, err := parser.Parse("Pipfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 13 {
		t.Fatalf("expected 13 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with versions and integrities
	expected := []struct {
		name      string
		version   string
		integrity string
	}{
		{"asgiref", "3.9.1", "sha256-a5ab6582236218e5ef1648f242fd9f10626cfd4de8dc377db215d5d5098e3142"},
		{"certifi", "2025.7.14", "sha256-6b31f564a415d79ee77df69d757bb49a5bb53bd9f756cbbe24394ffd6fc1f4b2"},
		{"idna", "3.10", "sha256-12f65c9b470abda6dc35cf8e63cc574b1c52b11df2c86030af0ac09b01b13ea9"},
		{"django", "5.2.4", "sha256-60c35bd96201b10c6e7a78121bd0da51084733efa303cc19ead021ab179cef5e"},
		{"requests", "2.32.4", "sha256-27babd3cda2a6d50b30443204ee89830707d396671944c998b5975b031ac2b2c"},
		{"nose", "1.3.7", "sha256-9ff7c6cc443f8c51994b34a667bbcf45afd6d945be7477b52e97516fd17c53ac"},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", exp.name, dep.Integrity, exp.integrity)
		}
	}

	// Verify nose is dev scope
	if dep, ok := depMap["nose"]; ok {
		if dep.Scope != core.Development {
			t.Errorf("nose scope = %v, want Development", dep.Scope)
		}
	}
}

func TestPyprojectToml(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/pyproject.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pyprojectParser{}
	res, err := parser.Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 7 {
		t.Fatalf("expected 7 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 7 packages with versions and scopes, including the build requirement
	expected := []struct {
		name    string
		version string
		scope   core.Scope
	}{
		{"Zope_interface", "6.3", core.Runtime},
		{"django", "^3.0.7", core.Runtime},
		{"pathlib2", "2.3.7.post1", core.Runtime},
		{"pytest", "^5.2", core.Development},
		{"sqlparse", "0.4.4", core.Test},
		{"wcwidth", "*", core.Development},
		{"poetry", ">=0.12", core.Build},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.Scope, exp.scope)
		}
	}
}

func TestPyprojectDeclarations(t *testing.T) {
	content := []byte(`[tool.poetry.dependencies]
python = "^3.12"
Django = "5.0"
requests = {version = "^2.32"}

[tool.poetry.dev-dependencies]
pytest = "8.0"

[tool.poetry.group.qa.dependencies]
Ruff = "0.12"

[project]
dependencies = [
  "Flask==3.0 ; python_version >= '3.10'",
  "flask==3.1",
]

[project.optional-dependencies]
docs = ["Sphinx>=8"]
`)

	result, err := (&pyprojectParser{}).Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := map[string]struct {
		name    string
		version string
		scope   core.Scope
	}{
		"tool/poetry/dependencies/django":           {"Django", "5.0", core.Runtime},
		"tool/poetry/dependencies/requests":         {"requests", "^2.32", core.Runtime},
		"tool/poetry/dev-dependencies/pytest":       {"pytest", "8.0", core.Development},
		"tool/poetry/group/qa/dependencies/ruff":    {"Ruff", "0.12", core.Runtime},
		"project/dependencies/flask":                {"Flask", "==3.0", core.Runtime},
		"project/dependencies/flask/2":              {"flask", "==3.1", core.Runtime},
		"project/optional-dependencies/docs/sphinx": {"Sphinx", ">=8", core.Optional},
	}
	if len(result.Declarations) != len(want) {
		t.Fatalf("Declarations has %d entries, want %d: %+v", len(result.Declarations), len(want), result.Declarations)
	}
	for _, declaration := range result.Declarations {
		expected, ok := want[declaration.Location]
		if !ok {
			t.Errorf("unexpected declaration at %q: %+v", declaration.Location, declaration)
			continue
		}
		if declaration.Name != expected.name || declaration.Version != expected.version || declaration.Scope != expected.scope {
			t.Errorf("declaration at %q = %+v, want name %q, version %q, scope %q",
				declaration.Location, declaration, expected.name, expected.version, expected.scope)
		}
	}
}

func TestPyprojectDeclarationLocationsAreDeterministic(t *testing.T) {
	content := []byte(`[tool.poetry.dependencies]
"Example_Pkg" = "1.0"
example-pkg = "2.0"

[tool.poetry.dev-dependencies]
"Dev_Pkg" = "1.0"
dev-pkg = "2.0"

[tool.poetry.group.qa.dependencies]
"QA_Pkg" = "1.0"
qa-pkg = "2.0"
`)

	result, err := (&pyprojectParser{}).Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := []struct {
		location string
		name     string
	}{
		{"tool/poetry/dependencies/example-pkg", "Example_Pkg"},
		{"tool/poetry/dependencies/example-pkg/2", "example-pkg"},
		{"tool/poetry/dev-dependencies/dev-pkg", "Dev_Pkg"},
		{"tool/poetry/dev-dependencies/dev-pkg/2", "dev-pkg"},
		{"tool/poetry/group/qa/dependencies/qa-pkg", "QA_Pkg"},
		{"tool/poetry/group/qa/dependencies/qa-pkg/2", "qa-pkg"},
	}
	if len(result.Declarations) != len(want) {
		t.Fatalf("Declarations has %d entries, want %d: %+v", len(result.Declarations), len(want), result.Declarations)
	}
	for i, expected := range want {
		declaration := result.Declarations[i]
		if declaration.Location != expected.location || declaration.Name != expected.name {
			t.Errorf("Declaration[%d] = %+v, want location %q and name %q", i, declaration, expected.location, expected.name)
		}
	}
}

func TestPyprojectPoetryLicenseFallback(t *testing.T) {
	content := []byte(`[project]
name = "hybrid-project"
version = "1.0.0"

[tool.poetry]
license = "MIT"
`)

	result, err := (&pyprojectParser{}).Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !slices.Equal(result.Licenses, []string{"MIT"}) {
		t.Errorf("Licenses = %q, want [MIT]", result.Licenses)
	}
}

func TestPyprojectLicenseTakesPrecedenceOverPoetry(t *testing.T) {
	content := []byte(`[project]
name = "hybrid-project"
license = "Apache-2.0"

[tool.poetry]
license = "MIT"
`)

	result, err := (&pyprojectParser{}).Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !slices.Equal(result.Licenses, []string{"Apache-2.0"}) {
		t.Errorf("Licenses = %q, want [Apache-2.0]", result.Licenses)
	}
}

func TestPoetryLock(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/poetry.lock", "poetry.lock", &poetryLockParser{}, 20)
	verifyVersions(t, depMap, map[string]string{
		"asgiref":            "3.7.2",
		"atomicwrites":       "1.4.1",
		"attrs":              "24.2.0",
		"colorama":           "0.4.6",
		"django":             "3.2.25",
		"importlib-metadata": "6.7.0",
		"more-itertools":     "9.1.0",
		"packaging":          "24.0",
		"pathlib2":           "2.3.7.post1",
		"pluggy":             "0.13.1",
		"py":                 "1.11.0",
		"pytest":             "5.4.3",
		"pytz":               "2025.2",
		"setuptools":         "68.0.0",
		"six":                "1.17.0",
		"sqlparse":           "0.4.4",
		"typing-extensions":  "4.7.1",
		"wcwidth":            "0.2.13",
		"zipp":               "3.15.0",
		"zope-interface":     "6.3",
	})
}

func TestRequirementsDevTxt(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/requirements-dev.txt", "requirements-dev.txt", &requirementsTxtParser{}, 51)
	verifyVersions(t, depMap, map[string]string{
		"astroid":  "==2.9.0",
		"attrs":    "==21.4.0",
		"boto3":    "==1.20.26",
		"coverage": "==6.2",
		"flake8":   "==4.0.1",
		"pytest":   "==6.2.5",
		"mypy":     "==0.812",
		"pylint":   "==2.12.2",
		"requests": "==2.26.0",
		"wheel":    "==0.37.1",
	})
}

func TestRequirementsFrozen(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/requirements.frozen", "requirements.frozen", &requirementsTxtParser{}, 3)
	verifyVersions(t, depMap, map[string]string{
		"asgiref":  "==3.2.7",
		"Django":   "==3.0.6",
		"sqlparse": "==0.3.1",
	})
}

func TestPdmLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/pdm.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pdmLockParser{}
	res, err := parser.Parse("pdm.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 3 {
		t.Fatalf("expected 3 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 3 packages with exact versions, scopes, and integrities
	// certifi - default group (runtime)
	if dep, ok := depMap["certifi"]; !ok {
		t.Error("expected certifi dependency")
	} else {
		if dep.Version != "2024.2.2" {
			t.Errorf("certifi version = %q, want %q", dep.Version, "2024.2.2")
		}
		if dep.Scope != core.Runtime {
			t.Errorf("certifi scope = %v, want Runtime", dep.Scope)
		}
		wantIntegrity := "sha256-dc383c07b76109f368f6106eee2b593b04a011ea4d55f652c6ca24a754d1cdd1"
		if dep.Integrity != wantIntegrity {
			t.Errorf("certifi integrity = %q, want %q", dep.Integrity, wantIntegrity)
		}
	}

	// requests - default group (runtime)
	if dep, ok := depMap["requests"]; !ok {
		t.Error("expected requests dependency")
	} else {
		if dep.Version != "2.31.0" {
			t.Errorf("requests version = %q, want %q", dep.Version, "2.31.0")
		}
		if dep.Scope != core.Runtime {
			t.Errorf("requests scope = %v, want Runtime", dep.Scope)
		}
		wantIntegrity := "sha256-58cd2187c01e70e6e26505bca751777aa9f2ee0b7f4300988b709f44e013003f"
		if dep.Integrity != wantIntegrity {
			t.Errorf("requests integrity = %q, want %q", dep.Integrity, wantIntegrity)
		}
	}

	// pytest - dev group (development)
	if dep, ok := depMap["pytest"]; !ok {
		t.Error("expected pytest dependency")
	} else {
		if dep.Version != "8.0.0" {
			t.Errorf("pytest version = %q, want %q", dep.Version, "8.0.0")
		}
		if dep.Scope != core.Development {
			t.Errorf("pytest scope = %v, want Development", dep.Scope)
		}
		wantIntegrity := "sha256-50fb9cbe836c3f20f0619a2e6a5e137e8e4d3e9c9e2e4e85c66a3d5a8d8e9a0f"
		if dep.Integrity != wantIntegrity {
			t.Errorf("pytest integrity = %q, want %q", dep.Integrity, wantIntegrity)
		}
	}
}

func TestUvLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/uv.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &uvLockParser{}
	res, err := parser.Parse("uv.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 36 {
		t.Fatalf("expected 36 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with exact versions and integrities (from sdist hashes)
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"alabaster":          {"0.7.16", "sha256-75a8b99c28a5dad50dd7f8ccdd447a121ddb3892da9e53d1ca5cca3106d58d65"},
		"babel":              {"2.16.0", "sha256-d1f3554ca26605fe173f3de0c65f750f5a42f924499bf134de6423582298e316"},
		"beautifulsoup4":     {"4.12.3", "sha256-74e3d1928edc070d21748185c46e3fb33490f22f52a3addee9aee0f4f7781051"},
		"certifi":            {"2024.8.30", "sha256-bec941d2aa8195e248a60b31ff9f0558284cf01a52591ceda73ea9afffd69fd9"},
		"charset-normalizer": {"3.4.0", "sha256-223217c3d4f82c3ac5e29032b3f1c2eb0fb591b72161f86d93f5719079dae93e"},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if dep.Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", name, dep.Integrity, exp.integrity)
		}
	}
}

func TestParsePEP508Requirement(t *testing.T) {
	tests := []struct {
		input string
		want  pep508Requirement
		ok    bool
	}{
		{"requests>=2.0", pep508Requirement{Name: "requests", Version: ">=2.0"}, true},
		{"requests (>=2.26,<3.0)", pep508Requirement{Name: "requests", Version: ">=2.26,<3.0"}, true},
		{"platformdirs (>=3.0.0,<5)", pep508Requirement{Name: "platformdirs", Version: ">=3.0.0,<5"}, true},
		{
			"importlib-metadata[perf] (>=6.0); python_version < '3.12'",
			pep508Requirement{Name: "importlib-metadata", Extras: []string{"perf"}, Version: ">=6.0", Marker: "python_version < '3.12'"},
			true,
		},
		{"requests[security, socks ]>=2.0", pep508Requirement{Name: "requests", Extras: []string{"security", "socks"}, Version: ">=2.0"}, true},
		{"Django>=3.0,<4.0", pep508Requirement{Name: "Django", Version: ">=3.0,<4.0"}, true},
		{"Flask == 0.8", pep508Requirement{Name: "Flask", Version: "== 0.8"}, true},
		{"pytest", pep508Requirement{Name: "pytest"}, true},
		{"numpy>=1.20; python_version>='3.8'", pep508Requirement{Name: "numpy", Version: ">=1.20", Marker: "python_version>='3.8'"}, true},
		{"pywin32 ; sys_platform == 'win32'", pep508Requirement{Name: "pywin32", Marker: "sys_platform == 'win32'"}, true},
		{
			"pip @ https://example.test/pip.whl#sha256=ab ; python_version >= '3.8'",
			pep508Requirement{Name: "pip", URL: "https://example.test/pip.whl#sha256=ab", Marker: "python_version >= '3.8'"},
			true,
		},
		{"pip @ https://example.test/a;b.whl", pep508Requirement{Name: "pip", URL: "https://example.test/a;b.whl"}, true},
		{"git+https://github.com/pygame/pygame@2.1.2", pep508Requirement{Name: "git"}, false},
		{"./local/path", pep508Requirement{}, false},
		{"requests[socks", pep508Requirement{Name: "requests"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, ok := parsePEP508Requirement(tt.input)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			tt.want.Text = strings.TrimSpace(tt.input)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func BenchmarkParsePEP508Requirement(b *testing.B) {
	inputs := []string{
		"requests>=2.0",
		"requests[security] (>=2.26,<3.0); python_version < '3.12'",
		"platformdirs (>=3.0.0,<5)",
	}

	b.ReportAllocs()
	for b.Loop() {
		for _, input := range inputs {
			if requirement, ok := parsePEP508Requirement(input); !ok || requirement.Name == "" {
				b.Fatal("empty dependency name")
			}
		}
	}
}

func TestPipCompileRequirementsIn(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-compile/requirements.in", "requirements.in", &requirementsTxtParser{}, 10)

	expectedNames := []string{
		"invoke", "black", "google-cloud-storage", "six", "progress",
		"questionary", "pyyaml", "semver", "Jinja2", "pip-tools",
	}
	for _, name := range expectedNames {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}
}

func TestPipCompileRequirementsTxt(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-compile/requirements.txt", "requirements.txt", &requirementsTxtParser{}, 38)
	verifyVersions(t, depMap, map[string]string{
		"black":                "==21.9b0",
		"google-cloud-storage": "==1.42.2",
		"invoke":               "==1.6.0",
		"jinja2":               "==3.0.1",
		"pip-tools":            "==6.2.0",
		"pyyaml":               "==5.4.1",
		"questionary":          "==1.10.0",
		"semver":               "==2.13.0",
		"six":                  "==1.16.0",
		"requests":             "==2.26.0",
	})
}

func TestPipCompileFrozen(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-compile/requirements.frozen", "requirements.frozen", &requirementsTxtParser{}, 1)
	verifyVersions(t, depMap, map[string]string{
		"black": "==21.9b0",
	})
}

func TestPipCompileExtrasIn(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-compile/requirements-extras.in", "requirements-extras.in", &requirementsTxtParser{}, 2)
	verifyVersions(t, depMap, map[string]string{
		"urllib3":              "==1.0.0",
		"django-dbfilestorage": "==1.0.0",
	})
}

func TestPoetryProjectLock(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/poetry-project/poetry.lock", "poetry.lock", &poetryLockParser{}, 77)
	verifyVersions(t, depMap, map[string]string{
		"anyio":             "4.12.0",
		"backports-tarfile": "1.2.0",
		"build":             "1.3.0",
		"certifi":           "2025.11.12",
		"coverage":          "7.12.0",
		"cryptography":      "46.0.3",
		"deepdiff":          "8.6.1",
		"dulwich":           "0.25.0",
	})
}

func TestRequirementsTestTxt(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/requirements/test.txt", "test.txt", &requirementsTxtParser{}, 15)
	verifyVersions(t, depMap, map[string]string{
		"attrs":        "==21.4.0",
		"execnet":      "==1.9.0",
		"iniconfig":    "==1.1.1",
		"packaging":    "==21.3",
		"pytest":       "==7.1.2",
		"pytest-xdist": "==2.5.0",
		"tomli":        "==2.0.1",
	})
}

func TestPipDependencyGraph(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-dependency-graph.json", "pip-dependency-graph.json", &pipDependencyGraphParser{}, 17)
	verifyVersions(t, depMap, map[string]string{
		"aiohttp":         "3.9.5",
		"aiosignal":       "1.3.1",
		"black":           "23.12.0",
		"click":           "8.1.7",
		"frozenlist":      "1.4.1",
		"idna":            "3.7",
		"multidict":       "6.0.5",
		"mypy-extensions": "1.0.0",
		"packaging":       "24.0",
		"pathspec":        "0.12.1",
	})
}

func TestPipResolvedDeps(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pip-resolved-dependencies.txt", "pip-resolved-dependencies.txt", &pipResolvedDepsParser{}, 3)
	verifyVersions(t, depMap, map[string]string{
		"asgiref":  "3.2.7",
		"Django":   "3.0.6",
		"sqlparse": "0.3.1",
	})
}

func TestSetupPy(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/setup.py")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &setupPyParser{}
	res, err := parser.Parse("setup.py", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) < 17 {
		t.Fatalf("expected at least 17 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of install_requires packages
	installRequires := map[string]string{
		"django-bootstrap3":            ">=6.2,<6.3",
		"lesscpy":                      "",
		"unicodecsv":                   "==0.14.1",
		"django-coffeescript":          ">=0.7,<0.8",
		"django-compressor":            ">=1.6,<1.7",
		"django-filter":                ">=0.11,<0.12",
		"django-representatives-votes": ">=0.0.13",
		"django-representatives":       ">=0.0.14",
		"django":                       ">=1.8,<1.9",
		"pytz":                         "==2015.7",
	}

	for name, wantVer := range installRequires {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
		if dep.Scope != core.Runtime {
			t.Errorf("%s scope = %v, want Runtime", name, dep.Scope)
		}
	}
}

func TestSetupCfg(t *testing.T) {
	content := []byte(`[metadata]
name = example
version = 1.2.3
license = GPL (>= 2, < 3)
license_files =
    LICENSE
classifiers =
    Development Status :: 5 - Production/Stable
    License :: OSI Approved :: MIT License

[options]
install_requires =
    requests>=2,<3

[options.extras_require]
test =
    pytest>=8
`)

	result, err := (&setupCfgParser{}).Parse("setup.cfg", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if result.Name != "example" || result.Version != "1.2.3" {
		t.Errorf("identity = %q %q, want example 1.2.3", result.Name, result.Version)
	}
	if len(result.Licenses) != 2 || result.Licenses[0] != "GPL (>= 2, < 3)" ||
		result.Licenses[1] != "License :: OSI Approved :: MIT License" {
		t.Errorf("Licenses = %q", result.Licenses)
	}
	if result.LicenseFile != "LICENSE" {
		t.Errorf("LicenseFile = %q, want LICENSE", result.LicenseFile)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("Dependencies = %d, want 2", len(result.Dependencies))
	}
	if result.Dependencies[0].Name != "requests" ||
		result.Dependencies[0].Version != ">=2,<3" ||
		result.Dependencies[0].Scope != core.Runtime {
		t.Errorf("runtime dependency = %#v", result.Dependencies[0])
	}
	if result.Dependencies[1].Name != "pytest" || result.Dependencies[1].Scope != core.Test {
		t.Errorf("test dependency = %#v", result.Dependencies[1])
	}
}

func TestPylockToml(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/pylock.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pylockTomlParser{}
	res, err := parser.Parse("pylock.toml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 20 {
		t.Fatalf("expected 20 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample packages with versions and integrities
	expected := []struct {
		name      string
		version   string
		integrity string
	}{
		{"blinker", "1.9.0", "sha256-ba0efaa9080b619ff2f3459d1d500c57bddea4a6b424b60a91141db6fd2f08bc"},
		{"certifi", "2025.7.14", "sha256-6b31f564a415d79ee77df69d757bb49a5bb53bd9f756cbbe24394ffd6fc1f4b2"},
		{"click", "8.2.1", "sha256-61a3265b914e850b85317d0b3109c7f8cd35a670f963866005d6ef1d5175a12b"},
		{"flask", "3.1.1", "sha256-07aae2bb5eaf77993ef57e357491839f5fd9f4dc281593a81a9e4d79a24f295c"},
		{"requests", "2.32.4", "sha256-27babd3cda2a6d50b30443204ee89830707d396671944c998b5975b031ac2b2c"},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", exp.name, dep.Integrity, exp.integrity)
		}
	}
}

func TestPipdeptreeJSON(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pipdeptree.json", "pipdeptree.json", &pipDependencyGraphParser{}, 17)
	verifyVersions(t, depMap, map[string]string{
		"aiohttp": "3.9.5",
		"black":   "23.12.0",
		"click":   "8.1.7",
	})
}

func TestPyprojectPEP621OptionalDeps(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/pep621-optional/pyproject.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pyprojectParser{}
	res, err := parser.Parse("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1 runtime + 1 lint + 2 dev + 2 testing + 3 modeling + 2 build = 11
	if len(res.Dependencies) != 11 {
		t.Fatalf("expected 11 dependencies, got %d", len(res.Dependencies))
	}

	type depKey struct {
		name    string
		version string
		scope   core.Scope
	}

	depMap := make(map[string]depKey)
	for _, d := range res.Dependencies {
		depMap[d.Name] = depKey{d.Name, d.Version, d.Scope}
	}

	expected := []depKey{
		{"sqlmodel", ">=0.0.16,<0.0.17", core.Runtime},
		{"pre-commit", ">=2.20.0", core.Development},
		{"ipython", "", core.Development},
		{"alembic", ">=1,<2", core.Development},
		{"pytest", ">=7,<8", core.Test},
		{"pytest-cov", "", core.Test},
		{"numpy", ">=1,<3", core.Optional},
		{"pandas", ">=1,<3", core.Optional},
		{"scipy", ">=1,<2", core.Optional},
		{"setuptools", ">=65", core.Build},
		{"wheel", "", core.Build},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.version, exp.version)
		}
		if dep.scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.scope, exp.scope)
		}
	}
}

func TestSetupPyExtrasRequire(t *testing.T) {
	content, err := os.ReadFile("../../testdata/pypi/setup.py")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &setupPyParser{}
	res, err := parser.Parse("setup.py", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Find the extras_require res.Dependencies by scope
	var testDeps []core.Dependency
	for _, d := range res.Dependencies {
		if d.Scope == core.Test {
			testDeps = append(testDeps, d)
		}
	}

	if len(testDeps) != 7 {
		t.Fatalf("expected 7 test-scope res.Dependencies from extras_require, got %d", len(testDeps))
	}

	testDepMap := make(map[string]core.Dependency)
	for _, d := range testDeps {
		testDepMap[d.Name] = d
	}

	expectedTestDeps := []string{
		"django-responsediff",
		"flake8",
		"pep8",
		"pytest",
		"pytest-django",
		"pytest-cov",
		"codecov",
	}

	for _, name := range expectedTestDeps {
		if _, ok := testDepMap[name]; !ok {
			t.Errorf("expected %s in extras_require testing res.Dependencies", name)
		}
	}
}

func TestPipenvGraphJSON(t *testing.T) {
	depMap := parseFixture(t, "../../testdata/pypi/pipenv.graph.json", "pipenv.graph.json", &pipDependencyGraphParser{}, 5)
	verifyVersions(t, depMap, map[string]string{
		"requests":           "2.31.0",
		"charset-normalizer": "3.3.2",
		"idna":               "3.7",
		"urllib3":            "2.2.1",
		"certifi":            "2024.2.2",
	})
}
