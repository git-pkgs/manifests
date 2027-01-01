package npm

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestNpmPackageJSON(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/package.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageJSONParser{}
	res, err := parser.Parse("package.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) == 0 {
		t.Fatal("expected dependencies, got none")
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Check babel dependency (runtime)
	if babel, ok := depMap["babel"]; !ok {
		t.Error("expected babel dependency")
	} else {
		if babel.Version != "^4.6.6" {
			t.Errorf("babel version = %q, want %q", babel.Version, "^4.6.6")
		}
		if babel.Scope != core.Runtime {
			t.Errorf("babel scope = %q, want %q", babel.Scope, core.Runtime)
		}
		if !babel.Direct {
			t.Error("babel should be direct dependency")
		}
	}

	// Check mocha dependency (dev)
	if mocha, ok := depMap["mocha"]; !ok {
		t.Error("expected mocha dependency")
	} else if mocha.Scope != core.Development {
		t.Errorf("mocha scope = %q, want %q", mocha.Scope, core.Development)
	}

	// Check alias handling
	if actual, ok := depMap["@some-scope/actual-package"]; !ok {
		t.Error("expected aliased dependency @some-scope/actual-package")
	} else if actual.Version != "^1.1.3" {
		t.Errorf("alias version = %q, want %q", actual.Version, "^1.1.3")
	}

	// Verify comment was filtered out
	if _, ok := depMap["// my comment"]; ok {
		t.Error("comment should have been filtered out")
	}
}

func TestNpmPackageJSONDeclarations(t *testing.T) {
	content := []byte(`{
  "dependencies": {
    "plain": "1.2.3",
    "alias": "npm:@scope/actual-package@^2.0.0",
    "@scope/package": "~3.0.0",
    "// note": "ignored"
  },
  "devDependencies": {"plain": "2.0.0"},
  "optionalDependencies": {"optional": "4.0.0"},
  "peerDependencies": {"peer": ">=5.0.0"}
}`)

	result, err := (&npmPackageJSONParser{}).Parse("package.json", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := map[string]struct {
		name    string
		version string
		scope   core.Scope
	}{
		"dependencies/plain":            {"plain", "1.2.3", core.Runtime},
		"dependencies/alias":            {"@scope/actual-package", "^2.0.0", core.Runtime},
		"dependencies/@scope%2Fpackage": {"@scope/package", "~3.0.0", core.Runtime},
		"devDependencies/plain":         {"plain", "2.0.0", core.Development},
		"optionalDependencies/optional": {"optional", "4.0.0", core.Optional},
		"peerDependencies/peer":         {"peer", ">=5.0.0", core.Runtime},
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

func TestNpmPackageLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// package-lock.json has many dependencies
	if len(res.Dependencies) < 100 {
		t.Fatalf("expected at least 100 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with exact versions and integrities
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"express":      {"4.15.3", "sha1-urZdDwOqgMNYQIly/HAPkWlEtmI="},
		"accepts":      {"1.3.3", "sha1-w8p0NJOGSMPg2cHjKN1otiLChMo="},
		"ajv":          {"4.11.8", "sha1-gv+wKynmYq5TvcIK8VlHcGc5xTY="},
		"ansi-regex":   {"2.1.1", "sha1-w7M6te42DYbg5ijwRorn7yfWVN8="},
		"ansi-styles":  {"2.2.1", "sha1-tDLdM1i2NM914eRmQ2gkBTPB3b4="},
		"body-parser":  {"1.17.2", "sha1-+IkqvI+eYn1Crtr7yma/WrmRBO4="},
		"bytes":        {"2.4.0", "sha1-fZcZb51br39pNeJZhVSe3SpsIzk="},
		"chalk":        {"1.1.3", "sha1-qBFcVeSnAv5NFQq9OHKCKn4J/Jg="},
		"content-type": {"1.0.2", "sha1-t9ETrueo3Se9IRM8TcJSnfFyHu0="},
		"cookie":       {"0.3.1", "sha1-5+Ch+e9DtMi6klxcWpboBtFoc7s="},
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

	// Check optional dependency
	if tweetnacl, ok := depMap["tweetnacl"]; ok {
		if tweetnacl.Scope != core.Optional {
			t.Errorf("tweetnacl scope = %v, want %v", tweetnacl.Scope, core.Optional)
		}
	}
}

func TestNpmPackageLockV1(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-lockfile-version-1/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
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

	// All 3 packages (semver-regex appears twice with different versions)
	expected := []string{"find-versions", "semver-regex"}
	for _, name := range expected {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}
}

func TestNpmPackageLockV2(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-lockfile-version-2/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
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

	// All 3 packages (semver-regex appears twice with different versions)
	expected := []string{"find-versions", "semver-regex"}
	for _, name := range expected {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}
}

func TestNpmPackageLockV2HoistedTransitiveIsNotDirect(t *testing.T) {
	content := []byte(`{
  "name": "example",
  "version": "1.0.0",
  "lockfileVersion": 2,
  "requires": true,
  "packages": {
    "": {
      "name": "example",
      "version": "1.0.0",
      "dependencies": {
        "direct-dependency": "1.0.0"
      }
    },
    "node_modules/direct-dependency": {
      "version": "1.0.0",
      "dependencies": {
        "hoisted-transitive": "1.0.0"
      }
    },
    "node_modules/hoisted-transitive": {
      "version": "1.0.0"
    }
  },
  "dependencies": {
    "direct-dependency": {
      "version": "1.0.0",
      "requires": {
        "hoisted-transitive": "1.0.0"
      }
    },
    "hoisted-transitive": {
      "version": "1.0.0"
    }
  }
}`)

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	depMap := make(map[string]core.Dependency)
	for _, dependency := range res.Dependencies {
		depMap[dependency.Name] = dependency
	}

	directDependency, ok := depMap["direct-dependency"]
	if !ok {
		t.Fatal("expected direct-dependency")
	}
	if !directDependency.Direct {
		t.Error("direct-dependency should be direct")
	}

	hoistedTransitive, ok := depMap["hoisted-transitive"]
	if !ok {
		t.Fatal("expected hoisted-transitive")
	}
	if hoistedTransitive.Direct {
		t.Error("hoisted-transitive should not be direct")
	}
}

func TestNpmPackageLockV3(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-lockfile-version-3/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages (the aliased @some-scope/actual-package, find-versions, semver-regex x2)
	expected := []string{"@some-scope/actual-package", "find-versions", "semver-regex"}
	for _, name := range expected {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}
	if _, ok := depMap["alias-package-name"]; ok {
		t.Error("aliased package reported under its install name")
	}
}

func TestParseNpmAlias(t *testing.T) {
	tests := []struct {
		name     string
		version  string
		wantName string
		wantVer  string
	}{
		{"pkg", "1.0.0", "pkg", "1.0.0"},
		{"alias", "npm:real-pkg@1.0.0", "real-pkg", "1.0.0"},
		{"alias", "npm:@scope/pkg@^2.0.0", "@scope/pkg", "^2.0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name+"->"+tt.version, func(t *testing.T) {
			gotName, gotVer := parseNpmAlias(tt.name, tt.version)
			if gotName != tt.wantName {
				t.Errorf("name = %q, want %q", gotName, tt.wantName)
			}
			if gotVer != tt.wantVer {
				t.Errorf("version = %q, want %q", gotVer, tt.wantVer)
			}
		})
	}
}

func TestExtractPackageName(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"node_modules/express", "express"},
		{"node_modules/@types/node", "@types/node"},
		{"node_modules/a/node_modules/b", "b"},
		{"node_modules/@scope/pkg/node_modules/nested", "nested"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := extractPackageName(tt.path)
			if got != tt.want {
				t.Errorf("extractPackageName(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestYarnLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/yarn.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &yarnLockParser{}
	res, err := parser.Parse("yarn.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 21 {
		t.Fatalf("expected 21 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 21 packages with exact versions
	expected := map[string]string{
		"body-parser":        "1.16.1",
		"bytes":              "2.4.0",
		"content-type":       "1.0.2",
		"debug":              "2.6.1",
		"depd":               "1.1.0",
		"ee-first":           "1.1.1",
		"http-errors":        "1.5.1",
		"iconv-lite":         "0.4.15",
		"inherits":           "2.0.3",
		"media-typer":        "0.3.0",
		"mime-db":            "1.26.0",
		"mime-types":         "2.1.14",
		"ms":                 "0.7.2",
		"on-finished":        "2.3.0",
		"qs":                 "6.2.1",
		"raw-body":           "2.2.0",
		"setprototypeof":     "1.0.2",
		"statuses":           "1.3.1",
		"alias-package-name": "1.1.3", // aliased from @some-scope/actual-package
		"type-is":            "1.6.14",
		"unpipe":             "1.0.0",
	}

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

func TestPnpmLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-lock.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pnpmLockParser{}
	res, err := parser.Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// pnpm-lock.yaml has 9 packages (ansi-styles appears at 2.2.0 and 2.2.1)
	if len(res.Dependencies) != 9 {
		t.Fatalf("expected 9 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string][]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = append(depMap[d.Name], d)
	}

	// Single-version packages with exact versions and integrities
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"ansi-regex":               {"2.1.1", "sha1-w7M6te42DYbg5ijwRorn7yfWVN8="},
		"chalk":                    {"1.1.3", "sha1-qBFcVeSnAv5NFQq9OHKCKn4J/Jg="},
		"escape-string-regexp":     {"1.0.5", "sha1-G2HAViGQqN/2rjuyzwIAyhMLhtQ="},
		"has-ansi":                 {"2.0.0", "sha1-NPUEnOHs3ysGSa8+8k5F7TVBbZE="},
		"strip-ansi":               {"3.0.1", "sha1-ajhfuIU9lS1f8F0Oiq+UJ43GPc8="},
		"supports-color":           {"2.0.0", "sha1-U10EXOa2Nj+kARcIRimZXp3zJMc="},
		"@typescript-eslint/types": {"5.13.0", "sha512-LmE/KO6DUy0nFY/OoQU0XelnmDt+V8lPQhh8MOVa7Y5k2gGRd6U9Kp3wAjhB4OHg57tUO0nOnwYQhRRyEAyOyg=="},
	}

	for name, exp := range expected {
		entries, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if entries[0].Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, entries[0].Version, exp.version)
		}
		if entries[0].Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", name, entries[0].Integrity, exp.integrity)
		}
	}

	// ansi-styles has 2 versions (2.2.0 and 2.2.1)
	ansiStyles, ok := depMap["ansi-styles"]
	if !ok {
		t.Fatal("expected ansi-styles dependency")
	}
	if len(ansiStyles) != 2 {
		t.Fatalf("expected 2 ansi-styles versions, got %d", len(ansiStyles))
	}
	versions := map[string]bool{}
	for _, d := range ansiStyles {
		versions[d.Version] = true
	}
	if !versions["2.2.0"] || !versions["2.2.1"] {
		t.Errorf("expected ansi-styles 2.2.0 and 2.2.1, got %v", versions)
	}
}

func TestBunLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/bun.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &bunLockParser{}
	res, err := parser.Parse("bun.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// isarray is a file: dependency with no version, may be skipped
	if len(res.Dependencies) < 10 {
		t.Fatalf("expected at least 10 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All packages with exact versions and integrities
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"@types/bun":   {"1.2.5", "sha512-w2OZTzrZTVtbnJew1pdFmgV99H0/L+Pvw+z1P67HaR18MHOzYnTYOi6qzErhK8HyT+DB782ADVPPE92Xu2/Opg=="},
		"@types/node":  {"22.13.10", "sha512-I6LPUvlRH+O6VRUqYOcMudhaIdUVWfsjnZavnsraHvpBwaEyMN29ry+0UVJhImYL16xsscu0aske3yA+uPOWfw=="},
		"@types/ws":    {"8.5.14", "sha512-bd/YFLW+URhBzMXurx7lWByOu+xzU9+kb3RboOteXYDfW+tr+JZa99OyNmPINEGB/ahzKrEuc8rcv4gnpJmxTw=="},
		"zod":          {"3.24.2", "sha512-lY7CDW43ECgW9u1TcT3IoXHflywfVqDYze4waEz812jR/bZ8FHDsl7pFQoSZTz5N+2NqRXs8GBwnAwo3ZNxqhQ=="},
		"babel":        {"6.23.0", "sha512-ZDcCaI8Vlct8PJ3DvmyqUz+5X2Ylz3ZuuItBe/74yXosk2dwyVo/aN7MCJ8HJzhnnJ+6yP4o+lDgG9MBe91DLA=="},
		"bun-types":    {"1.2.5", "sha512-3oO6LVGGRRKI4kHINx5PIdIgnLRb7l/SprhzqXapmoYkFl5m4j6EvALvbDVuuBFaamB46Ap6HCUxIXNLCGy+tg=="},
		"lodash":       {"4.17.21", "sha512-v2kDEe57lecTulaDIuNTPy3Ry4gLGJ6Z1O3vE1krgXZNrsQ+LFTGHVxVjcXPs17LhbZVGedAJv8XZ1tvj5FvSg=="},
		"prettier":     {"3.5.3", "sha512-QQtaxnoDJeAkDvDKWCLiwIXkTgRhwYDEQCghU9Z6q03iyek/rxRh/2lC3HB7P8sWT2xC/y5JDctPLBIGzHKbhw=="},
		"typescript":   {"5.8.2", "sha512-aJn6wq13/afZp/jT9QZmwEjDqqvSGp1VT5GVg+f/t6/oVyrgXM6BY1h9BRh/O5p3PlUPAe+WuiEZOmb/49RqoQ=="},
		"undici-types": {"6.20.0", "sha512-Ny6QZ2Nju20vw1SRHe3d9jVu6gJ+4e3+MMpqu7pqE5HT6WsTSlce++GQmK5UXS8mzV8DSYHrQH+Xrf2jVcuKNg=="},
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

func TestNpmShrinkwrap(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-shrinkwrap.json")
	if err != nil {
		t.Skipf("shrinkwrap fixture not found: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("npm-shrinkwrap.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) == 0 {
		t.Fatal("expected dependencies, got none")
	}
}

func Test2018PackageLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/2018-package-lock/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 1974 {
		t.Fatalf("expected 1974 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages
	samples := []string{
		"babel-plugin-transform-es2015-literals",
		"evp_bytestokey",
		"form-data",
		"html-comment-regex",
		"isomorphic-fetch",
		"json5",
		"os-tmpdir",
		"array-includes",
	}

	for _, name := range samples {
		if _, ok := depMap[name]; !ok {
			t.Errorf("expected %s dependency", name)
		}
	}
}

func TestNpmLocalFilePackageLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-local-file/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmPackageLockParser{}
	res, err := parser.Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// The src/other-package folder is covered by its node_modules link.
	if dep, ok := depMap["src"]; ok {
		t.Errorf("local folder reported as a package: %+v", dep)
	}

	expected := map[string]string{
		"react":        "18.3.1",
		"js-tokens":    "4.0.0",
		"left-pad":     "1.3.0",
		"lodash":       "4.17.21",
		"loose-envify": "1.4.0",
	}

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

	// other-package has no version (file: dependency)
	if dep, ok := depMap["other-package"]; !ok {
		t.Error("expected other-package dependency")
	} else {
		if dep.Version != "" {
			t.Errorf("other-package version = %q, want empty", dep.Version)
		}
		if dep.Source != (core.Source{Kind: core.SourcePath, Value: "src/other-package"}) || dep.RegistryURL != "" {
			t.Errorf("other-package source = %+v, registry = %q", dep.Source, dep.RegistryURL)
		}
	}
}

func TestNpmLocalFileYarnLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-local-file/yarn.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &yarnLockParser{}
	res, err := parser.Parse("yarn.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 5 {
		t.Fatalf("expected 5 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 5 packages
	expected := map[string]string{
		"js-tokens":     "4.0.0",
		"left-pad":      "1.3.0",
		"loose-envify":  "1.4.0",
		"other-package": "1.0.0",
		"react":         "18.3.1",
	}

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

func TestPnpmLockV5(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-lockfile-version-5/pnpm-lock.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pnpmLockParser{}
	res, err := parser.Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 108 {
		t.Fatalf("expected 108 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string][]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = append(depMap[d.Name], d)
	}

	// Sample of packages
	samples := map[string]string{
		"@babel/helper-string-parser":        "7.27.1",
		"@babel/helper-validator-identifier": "7.27.1",
		"@babel/types":                       "7.28.1",
		"acorn-babel":                        "0.11.1-38",
		"acorn":                              "5.7.4",
		"amdefine":                           "1.0.1",
		"ansi-regex":                         "2.1.1",
		"babel":                              "4.7.16",
		"chalk":                              "1.1.3",
	}

	for name, wantVer := range samples {
		entries, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if entries[0].Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, entries[0].Version, wantVer)
		}
	}

	// /debug/2.2.0_supports-color@1.2.0 drops its peer suffix.
	var debugVersions []string
	for _, d := range depMap["debug"] {
		debugVersions = append(debugVersions, d.Version)
	}
	if !reflect.DeepEqual(debugVersions, []string{"2.2.0", "2.6.9"}) {
		t.Errorf("debug versions = %q", debugVersions)
	}
}

func TestPnpmLockV6(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-lockfile-version-6/pnpm-lock.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pnpmLockParser{}
	res, err := parser.Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 108 {
		t.Fatalf("expected 108 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string][]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = append(depMap[d.Name], d)
	}

	// Sample of packages
	samples := map[string]string{
		"@babel/helper-string-parser":        "7.27.1",
		"@babel/helper-validator-identifier": "7.27.1",
		"@babel/types":                       "7.28.1",
		"acorn-babel":                        "0.11.1-38",
		"acorn":                              "5.7.4",
		"amdefine":                           "1.0.1",
		"brace-expansion":                    "1.1.12",
		"chalk":                              "1.1.3",
		"chokidar":                           "0.12.6",
		"commander":                          "0.6.1",
	}

	for name, wantVer := range samples {
		entries, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if entries[0].Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, entries[0].Version, wantVer)
		}
	}
}

func TestPnpmLockV9(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/pnpm-lockfile-version-9/pnpm-lock.yaml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pnpmLockParser{}
	res, err := parser.Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 108 {
		t.Fatalf("expected 108 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string][]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = append(depMap[d.Name], d)
	}

	// Sample of single-version packages
	expected := map[string]string{
		"@babel/helper-string-parser":        "7.27.1",
		"@babel/helper-validator-identifier": "7.27.1",
		"@babel/types":                       "7.28.1",
		"babel":                              "4.7.16",
		"mocha":                              "2.5.3",
		"zod":                                "3.24.2",
		"acorn":                              "5.7.4",
		"esprima-fb":                         "15001.1001.0-dev-harmony-fb",
	}

	for name, wantVer := range expected {
		entries, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if entries[0].Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, entries[0].Version, wantVer)
		}
	}

	// debug has 2 versions in the packages section
	debugDeps, ok := depMap["debug"]
	if !ok {
		t.Fatal("expected debug dependency")
	}
	if len(debugDeps) != 2 {
		t.Fatalf("expected 2 debug versions, got %d", len(debugDeps))
	}
	debugVersions := map[string]bool{}
	for _, d := range debugDeps {
		debugVersions[d.Version] = true
	}
	if !debugVersions["2.2.0"] || !debugVersions["2.6.9"] {
		t.Errorf("expected debug 2.2.0 and 2.6.9, got %v", debugVersions)
	}
}

func TestYarnWithGitRepo(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/yarn-with-git-repo/yarn.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &yarnLockParser{}
	res, err := parser.Parse("yarn.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(res.Dependencies))
	}

	if res.Dependencies[0].Name != "vue" {
		t.Errorf("expected vue, got %s", res.Dependencies[0].Name)
	}
	if res.Dependencies[0].Version != "2.6.12" {
		t.Errorf("vue version = %q, want %q", res.Dependencies[0].Version, "2.6.12")
	}
	want := core.Source{Kind: core.SourceGit, Value: "git+https://github.com/vuejs/vue.git", Ref: "bb253db0b3e17124b6d1fe93fbf2db35470a1347"}
	if dep := res.Dependencies[0]; dep.Source != want || dep.RegistryURL != "" {
		t.Errorf("vue source = %+v, registry = %q", dep.Source, dep.RegistryURL)
	}
}

func TestBowerJSON(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/bower.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &bowerParser{}
	res, err := parser.Parse("bower.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(res.Dependencies))
	}

	if res.Dependencies[0].Name != "jquery" {
		t.Errorf("expected jquery, got %s", res.Dependencies[0].Name)
	}
	if res.Dependencies[0].Version != ">= 1.9.1" {
		t.Errorf("jquery version = %q, want %q", res.Dependencies[0].Version, ">= 1.9.1")
	}
}

func TestDenoJSON(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/deno.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &denoJSONParser{}
	res, err := parser.Parse("deno.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages
	expected := map[string]string{
		"chalk":     "5.3.0",
		"lodash":    "",
		"@std/path": "^1.0.0",
		"@std/fs":   "",
	}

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

func TestDenoImportDependency(t *testing.T) {
	// https://github.com/git-pkgs/manifests/issues/116
	tests := []struct {
		key, spec string
		want      core.Dependency
		wantOk    bool
	}{
		{"chalk", "npm:chalk@5.3.0", core.Dependency{Name: "chalk", Version: "5.3.0", Ecosystem: "npm"}, true},
		{"@std/path", "jsr:@std/path@^1.0.0", core.Dependency{Name: "@std/path", Version: "^1.0.0"}, true},
		{"std/", "http://deno.land/std@0.200.0/", core.Dependency{Name: "std/", NoPURL: true, Source: core.Source{Kind: core.SourceURL, Value: "http://deno.land/std@0.200.0/"}}, true},
		{"react", "https://esm.sh/react@18", core.Dependency{Name: "react", NoPURL: true, Source: core.Source{Kind: core.SourceURL, Value: "https://esm.sh/react@18"}}, true},
		{"$utils/", "./src/utils/", core.Dependency{Name: "$utils/", NoPURL: true, Source: core.Source{Kind: core.SourcePath, Value: "./src/utils/"}}, true},
		{"shared", "../shared/mod.ts", core.Dependency{Name: "shared", NoPURL: true, Source: core.Source{Kind: core.SourcePath, Value: "../shared/mod.ts"}}, true},
		{"abs", "/opt/lib/mod.ts", core.Dependency{Name: "abs", NoPURL: true, Source: core.Source{Kind: core.SourcePath, Value: "/opt/lib/mod.ts"}}, true},
		{"local", "file:///tmp/mod.ts", core.Dependency{Name: "local", NoPURL: true, Source: core.Source{Kind: core.SourcePath, Value: "file:///tmp/mod.ts"}}, true},
		{"fs", "node:fs", core.Dependency{}, false},
		{"inline", "data:text/javascript,export default 1", core.Dependency{}, false},
		{"bare", "lodash", core.Dependency{}, false},
		{"", "https://esm.sh/react@18", core.Dependency{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			got, ok := denoImportDependency(tt.key, tt.spec)
			if ok != tt.wantOk {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOk)
			}
			if !ok {
				return
			}
			tt.want.Scope = core.Runtime
			tt.want.Direct = true
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDenoLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/deno.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &denoLockParser{}
	res, err := parser.Parse("deno.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages with versions and integrities
	expected := []struct {
		name      string
		version   string
		integrity string
	}{
		{"@std/fs", "1.0.3", "sha256-abc123"},
		{"@std/path", "1.0.6", "sha256-def456"},
		{"chalk", "5.3.0", "sha512-xyz789"},
		{"lodash", "4.17.21", "sha512-uvw012"},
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

func TestExtractPnpmPackageKey(t *testing.T) {
	tests := []struct {
		line    string
		indent  int
		wantKey string
		wantOk  bool
	}{
		{"  '@typescript-eslint/eslint-plugin@8.59.3':", 2, "@typescript-eslint/eslint-plugin@8.59.3", true},
		{"  acorn@5.7.4:", 2, "acorn@5.7.4", true},
		{"  /chalk/1.1.3:", 2, "/chalk/1.1.3", true},
		// Nested keys (deeper than the package indent) must be rejected.
		// https://github.com/git-pkgs/manifests/issues/32
		{"      '@typescript-eslint/parser':", 2, "", false},
		{"    peerDependenciesMeta:", 2, "", false},
		{"packages:", 2, "", false},
		{"  resolution: {integrity: sha512-xxx}", 2, "", false},
		// Package keys follow the indent width of the file.
		// https://github.com/git-pkgs/manifests/issues/108
		{"    acorn@5.7.4:", 4, "acorn@5.7.4", true},
		{"  acorn@5.7.4:", 4, "", false},
		{"        peerDependenciesMeta:", 4, "", false},
		{"  acorn@5.7.4:", 0, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			gotKey, gotOk := extractPnpmPackageKey(tt.line, tt.indent)
			if gotOk != tt.wantOk {
				t.Errorf("ok = %v, want %v", gotOk, tt.wantOk)
			}
			if gotKey != tt.wantKey {
				t.Errorf("key = %q, want %q", gotKey, tt.wantKey)
			}
		})
	}
}

func TestPnpmLockPeerDependenciesMeta(t *testing.T) {
	// https://github.com/git-pkgs/manifests/issues/32
	content := []byte(`lockfileVersion: '9.0'

packages:

  '@typescript-eslint/eslint-plugin@8.59.3':
    resolution: {integrity: sha512-PwFvSKsXGShKGW6n5bZOhGHEcCZXM8HofLK9fNsEwZXzFRjoY+XT1Vsf1zgyXdwTr0ZYz1/2tkZ0DBTT9jZjhw==}
    engines: {node: ^18.18.0 || ^20.9.0 || >=21.1.0}
    peerDependencies:
      '@typescript-eslint/parser': ^8.59.3
      eslint: ^8.57.0 || ^9.0.0 || ^10.0.0
    peerDependenciesMeta:
      '@typescript-eslint/parser':
        optional: true
      eslint:
        optional: true

  eslint@9.0.0:
    resolution: {integrity: sha512-xxx}
`)

	parser := &pnpmLockParser{}
	res, err := parser.Parse("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies, got %d: %+v", len(res.Dependencies), res.Dependencies)
	}
	if res.Dependencies[0].Name != "@typescript-eslint/eslint-plugin" || res.Dependencies[0].Version != "8.59.3" {
		t.Errorf("dep[0] = %s@%s, want @typescript-eslint/eslint-plugin@8.59.3", res.Dependencies[0].Name, res.Dependencies[0].Version)
	}
	if res.Dependencies[1].Name != "eslint" || res.Dependencies[1].Version != "9.0.0" {
		t.Errorf("dep[1] = %s@%s, want eslint@9.0.0", res.Dependencies[1].Name, res.Dependencies[1].Version)
	}
}

// reindent multiplies the leading spaces of every line by factor.
func reindent(content []byte, factor int) []byte {
	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		n := core.LeadingSpaces(line)
		lines[i] = strings.Repeat(" ", n*factor) + line[n:]
	}
	return []byte(strings.Join(lines, "\n"))
}

func TestPnpmLockIndentWidth(t *testing.T) {
	// https://github.com/git-pkgs/manifests/issues/108
	for _, fixture := range []string{
		"pnpm-lock.yaml",
		"pnpm-lockfile-version-5/pnpm-lock.yaml",
		"pnpm-lockfile-version-6/pnpm-lock.yaml",
		"pnpm-lockfile-version-9/pnpm-lock.yaml",
	} {
		t.Run(fixture, func(t *testing.T) {
			content, err := os.ReadFile("../../testdata/npm/" + fixture)
			if err != nil {
				t.Fatalf("failed to read fixture: %v", err)
			}

			parser := &pnpmLockParser{}
			want, err := parser.Parse("pnpm-lock.yaml", content)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if len(want.Dependencies) == 0 {
				t.Fatal("expected dependencies in original fixture")
			}

			got, err := parser.Parse("pnpm-lock.yaml", reindent(content, 2))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if !reflect.DeepEqual(got.Dependencies, want.Dependencies) {
				t.Errorf("reindented dependencies differ:\ngot  %+v\nwant %+v", got.Dependencies, want.Dependencies)
			}
		})
	}
}

func TestParsePnpmPackageKey(t *testing.T) {
	tests := []struct {
		key      string
		wantName string
		wantVer  string
	}{
		{"/chalk/1.1.3", "chalk", "1.1.3"},
		{"/@scope/pkg/2.0.0", "@scope/pkg", "2.0.0"},
		{"chalk@1.1.3", "chalk", "1.1.3"},
		{"@scope/pkg@2.0.0", "@scope/pkg", "2.0.0"},
		{"@typescript-eslint/types@5.13.0", "@typescript-eslint/types", "5.13.0"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			gotName, gotVer := parsePnpmPackageKey(tt.key)
			if gotName != tt.wantName {
				t.Errorf("name = %q, want %q", gotName, tt.wantName)
			}
			if gotVer != tt.wantVer {
				t.Errorf("version = %q, want %q", gotVer, tt.wantVer)
			}
		})
	}
}

func TestParseBunPackageKey(t *testing.T) {
	tests := []struct {
		key      string
		wantName string
		wantVer  string
	}{
		{"lodash@4.17.21", "lodash", "4.17.21"},
		{"@types/node@22.13.10", "@types/node", "22.13.10"},
		{"zod@3.24.2", "zod", "3.24.2"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			gotName, gotVer := parseBunPackageKey(tt.key)
			if gotName != tt.wantName {
				t.Errorf("name = %q, want %q", gotName, tt.wantName)
			}
			if gotVer != tt.wantVer {
				t.Errorf("version = %q, want %q", gotVer, tt.wantVer)
			}
		})
	}
}

func TestNpmLsJSON(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-ls.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &npmLsParser{}
	res, err := parser.Parse("npm-ls.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All packages with expected versions
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"ansicolor":      {"1.1.93", ""},
		"babel-cli":      {"6.26.0", ""},
		"debug":          {"2.6.9", "sha512-bC7ElrdJaJnPbAP+1EotYvqZsb3ecl5wi6Bfi6BJTUcNowp6cvspg0jXznRTKDjm/E7AdgFBVeAPVMNcKGsHMA=="},
		"babel-polyfill": {"6.26.0", ""},
		"core-js":        {"2.6.12", ""},
		"lodash":         {"4.17.21", ""},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if exp.version != "" && dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if exp.integrity != "" && dep.Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", name, dep.Integrity, exp.integrity)
		}
	}
}

func TestNpmLsNestedVersions(t *testing.T) {
	// ms is hoisted at 2.1.3 and nested under debug at 2.0.0.
	content := []byte(`{"name":"app","dependencies":{
  "ms":{"version":"2.1.3"},
  "debug":{"version":"2.6.9","dependencies":{"ms":{"version":"2.0.0"}}}
}}`)
	want := []string{"debug@2.6.9", "ms@2.0.0", "ms@2.1.3"}
	// Go randomizes map order on every range, so repeated runs catch an unsorted walk.
	for range 100 {
		res, err := (&npmLsParser{}).Parse("npm-ls.json", content)
		if err != nil {
			t.Fatal(err)
		}
		if got := npmLsVersions(res.Dependencies); !slices.Equal(got, want) {
			t.Fatalf("dependencies = %q, want %q", got, want)
		}
	}
}

func TestNpmLsRepeatedVersions(t *testing.T) {
	// b@1.0.0 appears twice and only its second copy lists c, and a@1.0.0 is dev in one place only.
	content := []byte(`{"name":"app","dependencies":{
  "a":{"version":"1.0.0","dependencies":{"b":{"version":"1.0.0"}}},
  "x":{"version":"1.0.0","dependencies":{
    "a":{"version":"1.0.0","dev":true},
    "b":{"version":"1.0.0","dependencies":{"c":{"version":"3.0.0"}}}
  }}
}}`)
	res, err := (&npmLsParser{}).Parse("npm-ls.json", content)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a@1.0.0", "b@1.0.0", "x@1.0.0", "c@3.0.0"}
	if got := npmLsVersions(res.Dependencies); !slices.Equal(got, want) {
		t.Errorf("dependencies = %q, want %q", got, want)
	}
	// The first copy in sorted order wins, so a stays runtime on every run.
	if res.Dependencies[0].Scope != core.Runtime {
		t.Errorf("a scope = %q, want runtime", res.Dependencies[0].Scope)
	}
}

func npmLsVersions(deps []core.Dependency) []string {
	out := make([]string, 0, len(deps))
	for _, dep := range deps {
		out = append(out, dep.Name+"@"+dep.Version)
	}
	return out
}

func TestYarnV4Lock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/yarn-v4-lockfile/yarn.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &yarnLockParser{}
	res, err := parser.Parse("yarn.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should have 6 packages (excluding workspace)
	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All packages with expected versions
	expected := map[string]string{
		"js-tokens":      "4.0.0",
		"left-pad":       "1.3.0",
		"loose-envify":   "1.4.0",
		"react":          "18.3.1",
		"fsevents":       "2.3.2",
		"strip-ansi-cjs": "6.0.1",
	}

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

	// Check that workspace was excluded
	if _, ok := depMap["yarn-lock"]; ok {
		t.Error("workspace package should be excluded")
	}
}

// TestPackageLockPathsAgree keeps the line scanner and the JSON decoder from
// drifting apart on the lockfiles npm itself writes.
func TestPackageLockPathsAgree(t *testing.T) {
	paths := []string{
		"../../testdata/npm/npm-lockfile-version-1/package-lock.json",
		"../../testdata/npm/npm-lockfile-version-2/package-lock.json",
		"../../testdata/npm/npm-lockfile-version-3/package-lock.json",
		"../../testdata/npm/npm-lockfile-alias/package-lock.json",
		"../../testdata/npm/npm-local-file/package-lock.json",
		"../../testdata/misc/multiple_versions/package-lock.json",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			scanned := parsePackageLockV3Lines(content)
			if len(scanned) == 0 {
				t.Fatal("line scanner read no dependencies")
			}
			decoded, err := decodePackageLock(content)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(scanned, decoded) {
				t.Fatalf("line scanner gave %+v, decoder gave %+v", scanned, decoded)
			}
		})
	}
}

func TestPackageLockAliasesUseRealPackageName(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/npm-lockfile-alias/package-lock.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&npmPackageLockParser{}).Parse("package-lock.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	type got struct {
		name, version string
		scope         core.Scope
		direct        bool
	}
	// The workspace folder packages/foo is reported only through its node_modules link.
	want := []got{
		{"foo", "", core.Runtime, false},
		{"lodash", "4.17.21", core.Runtime, true},
		{"plain", "1.2.0", core.Runtime, true},
		{"left-pad", "1.3.0", core.Runtime, false},
		{"name", "1.0.1", core.Runtime, false},
		{"@types/node", "20.11.5", core.Development, true},
		{"plain", "2.0.0", core.Runtime, false},
	}
	var deps []got
	for _, dep := range res.Dependencies {
		deps = append(deps, got{dep.Name, dep.Version, dep.Scope, dep.Direct})
	}
	if !reflect.DeepEqual(deps, want) {
		t.Errorf("dependencies = %+v, want %+v", deps, want)
	}
}

func TestPackageLockAliasCompactJSON(t *testing.T) {
	content := []byte(`{"name":"app","lockfileVersion":3,"packages":{"":{"name":"app","dependencies":{"my-lodash":"npm:lodash@^4.17.21"}},"node_modules/my-lodash":{"name":"lodash","version":"4.17.21","resolved":"https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz"}}}`)
	res, err := (&npmPackageLockParser{}).Parse("package-lock.json", content)
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{{
		Name: "lodash", Version: "4.17.21", DirectKnown: true, Scope: core.Runtime, Direct: true,
		RegistryURL: "https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz",
	}}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

// ms 2.0.0 is installed three times, with another hash each time. A caller that
// keeps the first one must get the same one in every run.
func TestPackageLockV1Order(t *testing.T) {
	content := []byte(`{"name":"app","lockfileVersion":1,"dependencies":{
		"send":{"version":"0.18.0","dependencies":{"ms":{"version":"2.0.0","integrity":"sha1-c"},"depd":{"version":"2.0.0"}}},
		"ms":{"version":"2.1.3"},
		"finalhandler":{"version":"1.2.0","dependencies":{"ms":{"version":"2.0.0"}}},
		"debug":{"version":"2.6.9","dependencies":{"ms":{"version":"2.0.0","integrity":"sha1-a"}}},
		"accepts":{"version":"1.3.8"}
	}}`)
	want := []string{
		"accepts 1.3.8 ", "debug 2.6.9 ", "ms 2.0.0 sha1-a", "finalhandler 1.2.0 ", "ms 2.0.0 ",
		"ms 2.1.3 ", "send 0.18.0 ", "depd 2.0.0 ", "ms 2.0.0 sha1-c",
	}
	for range 10 {
		result, err := (&npmPackageLockParser{}).Parse("package-lock.json", content)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, dep := range result.Dependencies {
			got = append(got, dep.Name+" "+dep.Version+" "+dep.Integrity)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got  %q\nwant %q", got, want)
		}
	}
}

func TestPackageLockV1Alias(t *testing.T) {
	content := []byte(`{"name":"app","lockfileVersion":1,"dependencies":{
  "my-lodash":{"version":"npm:lodash@4.17.21","resolved":"https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz"},
  "scoped-alias":{"version":"npm:@types/node@20.11.5","dev":true}}}`)
	res, err := (&npmPackageLockParser{}).Parse("package-lock.json", content)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]core.Dependency)
	for _, dep := range res.Dependencies {
		got[dep.Name] = dep
	}
	if dep := got["lodash"]; dep.Version != "4.17.21" {
		t.Errorf("lodash = %+v", dep)
	}
	if dep := got["@types/node"]; dep.Version != "20.11.5" || dep.Scope != core.Development {
		t.Errorf("@types/node = %+v", dep)
	}
	if len(got) != 2 {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}
