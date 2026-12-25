package manifests

import (
	"os"
	"testing"
)

func TestRebarConfigParse(t *testing.T) {
	content, err := os.ReadFile("testdata/rebar/rebar.config")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("rebar.config", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "hex" || got.Kind != Manifest || len(got.Dependencies) != 18 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
	if dep := got.Dependencies[3]; dep.Name != "jiffy_fork" || dep.PURL != "pkg:hex/jiffy_fork" {
		t.Errorf("renamed dependency = %+v", dep)
	}
	if declaration := got.Declarations[3]; declaration.Location != "deps/jiffy" || declaration.PURL != "pkg:hex/jiffy_fork" {
		t.Errorf("renamed declaration = %+v", declaration)
	}
	if dep := got.Dependencies[5]; dep.Source.Kind != SourceGit || dep.Source.Tag != "2.5.3" {
		t.Errorf("git dependency = %+v", dep)
	}
}

func TestAppSrcParse(t *testing.T) {
	content, err := os.ReadFile("testdata/rebar/myapp.app.src")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("src/myapp.app.src", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "hex" || got.Kind != Manifest || got.Name != "myapp" || len(got.Dependencies) != 4 {
		t.Fatalf("got %s %s %q with %d dependencies", got.Ecosystem, got.Kind, got.Name, len(got.Dependencies))
	}
	if got.Metadata.Description == nil || len(got.Metadata.Links) != 2 {
		t.Errorf("metadata = %+v", got.Metadata)
	}
	if dep := got.Dependencies[0]; dep.Name != "cowboy" || dep.PURL != "pkg:hex/cowboy" {
		t.Errorf("first dependency = %+v", dep)
	}
}
