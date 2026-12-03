package manifests

import (
	"os"
	"testing"
)

func TestClojureDepsEDNParse(t *testing.T) {
	content, err := os.ReadFile("testdata/clojure/deps.edn")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("deps.edn", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "clojars" || got.Kind != Manifest || len(got.Dependencies) != 13 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
	if dep := got.Dependencies[0]; dep.Name != "org.clojure/clojure" || dep.PURL != "pkg:clojars/org.clojure%2Fclojure" {
		t.Errorf("first dependency = %+v", dep)
	}
	if dep := got.Dependencies[4]; dep.Source.Kind != SourceGit || dep.Source.Value != "https://github.com/clojure/tools.build.git" {
		t.Errorf("git dependency = %+v", dep)
	}
	if declaration := got.Declarations[8]; declaration.Scope != Test || declaration.PURL != "pkg:clojars/lambdaisland%2Fkaocha" {
		t.Errorf("alias declaration = %+v", declaration)
	}
}

func TestClojureBBEDNParse(t *testing.T) {
	content, err := os.ReadFile("testdata/clojure/bb.edn")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("bb.edn", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "clojars" || got.Kind != Manifest || len(got.Dependencies) != 2 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
}
