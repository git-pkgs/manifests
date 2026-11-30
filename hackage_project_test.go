package manifests

import (
	"os"
	"testing"
)

func TestHackageStackYAMLParse(t *testing.T) {
	content, err := os.ReadFile("testdata/hackage/stack.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("nested/stack.yaml", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "hackage" || got.Kind != Manifest || len(got.Dependencies) != 10 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
	if dep := got.Dependencies[1]; dep.Name != "text" || dep.PURL != "pkg:hackage/text" || !dep.Direct {
		t.Errorf("hackage dependency = %+v", dep)
	}
	if dep := got.Dependencies[3]; dep.PURL != "" || dep.Ecosystem != "" || dep.Source.Kind != SourceGit {
		t.Errorf("git dependency = %+v", dep)
	}
	if declaration := got.Declarations[0]; declaration.PURL != "pkg:hackage/acme-missiles" {
		t.Errorf("declaration = %+v", declaration)
	}
}

func TestHackageCabalProjectParse(t *testing.T) {
	content, err := os.ReadFile("testdata/hackage/cabal.project")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("cabal.project", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "hackage" || got.Kind != Manifest || len(got.Dependencies) != 12 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
	if dep := got.Dependencies[3]; dep.Name != "aeson" || dep.PURL != "pkg:hackage/aeson" || dep.Direct {
		t.Errorf("constraint dependency = %+v", dep)
	}
	if dep := got.Dependencies[6]; dep.PURL != "" || dep.Source.Rel != "network" {
		t.Errorf("repository dependency = %+v", dep)
	}
}
