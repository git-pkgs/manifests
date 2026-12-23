package manifests

import (
	"os"
	"testing"
)

func TestDependenciesPropertiesIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"dependencies.properties", "lib/development/dependencies.properties", "devel-dependencies.properties"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	for _, path := range []string{"gradle.properties", "mydependencies.properties"} {
		if eco, _, ok := Identify(path); ok && eco == "maven" {
			t.Errorf("%s should not be identified as maven", path)
		}
	}

	content, err := os.ReadFile("testdata/maven/dependencies-properties/test-dependencies.properties")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("test-dependencies.properties", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Manifest || len(got.Dependencies) != 2 || len(got.Declarations) != 2 {
		t.Fatalf("got %s %s with %d dependencies and %d declarations", got.Ecosystem, got.Kind, len(got.Dependencies), len(got.Declarations))
	}
	for i, want := range []string{"pkg:maven/junit/junit", "pkg:maven/org.mockito/mockito-core"} {
		if dep := got.Dependencies[i]; dep.PURL != want || dep.Scope != Test {
			t.Errorf("dependency %d = %s %s, want %s test", i, dep.PURL, dep.Scope, want)
		}
	}
}
