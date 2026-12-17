package manifests

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetuptoolsDynamicFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"runtime.deps": "# comment\nrequests>=2\n", "more": "attrs\n", "test.deps": "pytest>=8\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte(`[project]
name = "example"
dynamic = ["dependencies", "optional-dependencies"]
[tool.setuptools.dynamic]
dependencies = {file = ["runtime.deps", "missing", "../../escape", "more"]}
[tool.setuptools.dynamic.optional-dependencies]
test = {file = "test.deps"}
`)
	const file = "pkg/pyproject.toml"
	plain, err := Parse(file, data)
	if err != nil || len(plain.Dependencies) != 0 || len(plain.Diagnostics) == 0 {
		t.Fatalf("content-only: %+v %v", plain, err)
	}
	parsed, err := Parse(file, data, Options{SetuptoolsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Diagnostics) != 2 || len(parsed.Declarations) != 3 || len(parsed.Dependencies) != 3 {
		t.Fatalf("%+v", parsed)
	}
	for i, name := range []string{"requests", "attrs", "pytest"} {
		dep := parsed.Dependencies[i]
		if dep.Name != name || dep.PURL == "" {
			t.Errorf("dependency %d: %+v", i, dep)
		}
	}
	if parsed.Dependencies[2].Scope != Test {
		t.Error("missing test scope")
	}
}

func TestSetuptoolsRefusesEscapingSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "deps")
	if err := os.WriteFile(outside, []byte("outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "deps")); err != nil {
		t.Skip(err)
	}
	result, err := Parse("pyproject.toml", []byte(`[project]
dynamic=["dependencies"]
[tool.setuptools.dynamic]
dependencies={file="deps"}`), Options{SetuptoolsRoot: root})
	if err != nil || len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestSetuptoolsDynamicReadLimits(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "big"), make([]byte, (4<<20)+1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok"), []byte("attrs"), 0600); err != nil {
		t.Fatal(err)
	}
	data := []byte(`[project]
dynamic=["dependencies"]
[tool.setuptools.dynamic]
dependencies={file=["big","/absolute","C:/outside","ok"]}`)
	result, err := Parse("pyproject.toml", data, Options{SetuptoolsRoot: root})
	if err != nil || len(result.Diagnostics) != 3 || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "attrs" {
		t.Fatalf("%+v %v", result, err)
	}
}
