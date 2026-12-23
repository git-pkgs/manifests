package manifests

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	if err != nil || len(plain.Dependencies) != 0 || len(plain.Diagnostics) != 5 || plain.Diagnostics[0].Message != "repository access unavailable" {
		t.Fatalf("content-only: %+v %v", plain, err)
	}
	parsed, err := Parse(filepath.Join(root, file), data, Options{FSRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "tool/setuptools/dynamic/dependencies/"
	want := []Diagnostic{{Location: prefix + "missing", Message: "file absent"}, {Location: prefix + "..%2F..%2Fescape", Message: "outside repository"}}
	if !slices.Equal(parsed.Diagnostics, want) || len(parsed.Declarations) != 3 || len(parsed.Dependencies) != 3 {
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
	result, err := Parse(filepath.Join(root, "pyproject.toml"), []byte(`[project]
dynamic=["dependencies"]
[tool.setuptools.dynamic]
dependencies={file="deps"}`), Options{FSRoot: root})
	if err != nil || len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "outside repository") {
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
	if err := os.WriteFile(filepath.Join(root, "invalid"), []byte("!\n!\n!\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "full"), []byte("#"+strings.Repeat("x", (4<<20)-1)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, files, message string
		count                int
	}{
		{"oversize", `"big","ok"`, "byte limit reached", 1},
		{"aggregate", `"ok","full"`, "byte limit reached", 1},
		{"absolute", `"/absolute"`, "outside repository", 0},
		{"backslash absolute", `'\absolute'`, "outside repository", 0},
		{"directory", `"."`, "not a regular file", 0},
		{"unsupported", `"invalid"`, "unsupported requirement", 0},
		{"file count", strings.Repeat(`"ok",`, 64) + `"ok"`, "too many files", 64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(`[project]
dynamic=["dependencies"]
[tool.setuptools.dynamic]
dependencies={file=[` + tc.files + `]}`)
			result, err := Parse(filepath.Join(root, "pyproject.toml"), data, Options{FSRoot: root})
			if err != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0].Message != tc.message || len(result.Dependencies) != tc.count {
				t.Fatalf("%+v %v", result, err)
			}
		})
	}
}

func TestPoetryDynamicDependencies(t *testing.T) {
	result, err := Parse("pyproject.toml", []byte(`[project]
dynamic=["dependencies","optional-dependencies"]
[tool.poetry.dependencies]
requests="^2"
attrs="*"`))
	if err != nil || len(result.Diagnostics) != 0 || len(result.Dependencies) != 2 {
		t.Fatalf("%+v %v", result, err)
	}
}
