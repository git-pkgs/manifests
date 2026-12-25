package manifests

import (
	"os"
	"reflect"
	"testing"
)

func TestPublishedPOMIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"example-lib-1.0.0.pom", "org/example/example-lib/1.0.0/example-lib-1.0.0.pom"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}

	const path = "testdata/maven/published-pom/example-lib-1.0.0.pom"
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// FSRoot covers testdata/maven/pom.xml, which a pom.xml in this directory would read as its parent.
	got, err := Parse(path, content, Options{FSRoot: "testdata/maven"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Manifest || got.Name != "org.example:example-lib" || got.Version != "1.0.0" {
		t.Fatalf("got %s %s %q %q", got.Ecosystem, got.Kind, got.Name, got.Version)
	}
	if !reflect.DeepEqual(got.Licenses, []string{"Apache-2.0"}) {
		t.Errorf("licenses = %v", got.Licenses)
	}
	want := map[string][2]string{
		"com.squareup.okio:okio":                  {"3.6.0", "runtime"},
		"org.example:example-core":                {"1.0.0", "runtime"},
		"org.glassfish.jersey.core:jersey-client": {"${jersey.version}", "runtime"},
		"org.slf4j:slf4j-api":                     {"2.0.16", "optional"},
		"org.junit.jupiter:junit-jupiter":         {"5.11.3", "test"},
	}
	if len(got.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies: %+v", len(got.Dependencies), got.Dependencies)
	}
	for _, dep := range got.Dependencies {
		if w := want[dep.Name]; dep.Version != w[0] || string(dep.Scope) != w[1] {
			t.Errorf("%s = %q %s, want %q %s", dep.Name, dep.Version, dep.Scope, w[0], w[1])
		}
	}
	if len(got.Declarations) != 6 || got.Declarations[0].Location != "parent/org.example:example-parent" {
		t.Errorf("declarations = %+v", got.Declarations)
	}
	if purl := got.Dependencies[0].PURL; purl != "pkg:maven/com.squareup.okio/okio" {
		t.Errorf("PURL = %q", purl)
	}
}

func TestPublishedPOMRelocation(t *testing.T) {
	const path = "testdata/maven/published-pom/old-lib-2.1.pom"
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(path, content)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dependencies) != 0 || len(got.Replacements) != 1 {
		t.Fatalf("got %d dependencies and replacements %+v", len(got.Dependencies), got.Replacements)
	}
	r := got.Replacements[0]
	if r.Name != "org.example.old:old-lib" || r.Version != "2.1" || r.ReplacementName != "org.example:new-lib" ||
		r.ReplacementVersion != "2.1" || r.Location != "distributionManagement/relocation" {
		t.Errorf("replacement = %+v", r)
	}
}
