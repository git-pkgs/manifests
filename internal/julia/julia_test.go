package julia

import (
	"os"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestJuliaProject(t *testing.T) {
	content, err := os.ReadFile("../../testdata/julia/Project.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &juliaProjectParser{}
	res, err := parser.Parse("Project.toml", content)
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

	// Check JSON with compat version
	if dep, ok := depMap["JSON"]; !ok {
		t.Error("expected JSON dependency")
	} else {
		if dep.Version != "0.21" {
			t.Errorf("expected JSON compat version 0.21, got %s", dep.Version)
		}
		if !dep.Direct {
			t.Error("expected direct dependency")
		}
	}

	// Check HTTP with compat version
	if dep, ok := depMap["HTTP"]; !ok {
		t.Error("expected HTTP dependency")
	} else if dep.Version != "1.0" {
		t.Errorf("expected HTTP compat version 1.0, got %s", dep.Version)
	}

	// Check Dates without compat version
	if dep, ok := depMap["Dates"]; !ok {
		t.Error("expected Dates dependency")
	} else if dep.Version != "" {
		t.Errorf("expected Dates version empty (no compat), got %s", dep.Version)
	}
}

func TestJuliaManifest(t *testing.T) {
	content, err := os.ReadFile("../../testdata/julia/Manifest.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &juliaManifestParser{}
	res, err := parser.Parse("Manifest.toml", content)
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

	// Check Dates
	if dep, ok := depMap["Dates"]; !ok {
		t.Error("expected Dates dependency")
	} else if dep.Version != "1.8.5+0" {
		t.Errorf("expected Dates version 1.8.5+0, got %s", dep.Version)
	}

	// Check HTTP
	if dep, ok := depMap["HTTP"]; !ok {
		t.Error("expected HTTP dependency")
	} else if dep.Version != "1.5.0" {
		t.Errorf("expected HTTP version 1.5.0, got %s", dep.Version)
	}

	// Check JSON
	if dep, ok := depMap["JSON"]; !ok {
		t.Error("expected JSON dependency")
	} else if dep.Version != "0.21.4" {
		t.Errorf("expected JSON version 0.21.4, got %s", dep.Version)
	}
}

// Julia 1.6 and earlier write each package as a top-level [[Name]] table,
// without the deps table and manifest_format key that 1.7 added.
func TestJuliaManifestFormat1(t *testing.T) {
	content, err := os.ReadFile("../../testdata/julia/manifest-format-1/Manifest.toml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &juliaManifestParser{}
	res, err := parser.Parse("Manifest.toml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	want := map[string]string{
		"Dates":   "pkg:julia/Dates?uuid=ade2ca70-3891-5945-98fb-dc099432e06a",
		"HTTP":    "pkg:julia/HTTP@0.9.1?uuid=cd3eb016-35fb-5094-929b-558a96fad6f3",
		"JSON":    "pkg:julia/JSON@0.21.1?uuid=682c06a0-de6a-54ab-a142-c8b1cf79cde6",
		"Printf":  "pkg:julia/Printf?uuid=de0858da-6303-5e67-8744-51eddeeeb8d7",
		"Unicode": "pkg:julia/Unicode?uuid=4ec0a83e-493e-50e2-b9ac-8f72acf5a8f5",
	}
	if len(res.Dependencies) != len(want) {
		t.Fatalf("expected %d dependencies, got %d", len(want), len(res.Dependencies))
	}
	for _, dep := range res.Dependencies {
		if dep.PURL != want[dep.Name] {
			t.Errorf("%s: PURL %q, want %q", dep.Name, dep.PURL, want[dep.Name])
		}
	}
}

func TestJuliaRequire(t *testing.T) {
	content, err := os.ReadFile("../../testdata/julia/REQUIRE")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &juliaRequireParser{}
	res, err := parser.Parse("REQUIRE", content)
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

	// Sample of packages with versions
	expected := map[string]string{
		"julia":      "0.3",
		"Colors":     "0.3.4",
		"Codecs":     "",
		"Compose":    "0.3.11",
		"DataFrames": "0.4.2",
		"Gadfly":     "0.7-",
		"Iterators":  "0.1.5",
		"Plots":      "0.12 0.15",
		"Showoff":    "0.0.3",
		"Homebrew":   "",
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

	// Verify commented packages are excluded
	if _, ok := depMap["MySQL"]; ok {
		t.Error("MySQL should be excluded (in comment section)")
	}
}
