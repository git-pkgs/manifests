package manifests

import (
	"os"
	"testing"
)

func TestGradleModuleIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"example-1.0.0.module", "build/publications/maven/module.json"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	if _, _, ok := Identify("web/modules/custom/example/example.module"); ok {
		t.Error("a Drupal example.module should not be identified")
	}

	content, err := os.ReadFile("testdata/maven/gradle-module/example-1.0.0.module")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("example-1.0.0.module", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Manifest || len(got.Dependencies) != 6 || len(got.Declarations) != 11 {
		t.Fatalf("got %s %s with %d dependencies and %d declarations", got.Ecosystem, got.Kind, len(got.Dependencies), len(got.Declarations))
	}
	if purl := got.Dependencies[0].PURL; purl != "pkg:maven/com.squareup.okio/okio" {
		t.Errorf("dependency PURL = %q", purl)
	}
	if purl := got.Declarations[10].PURL; purl != "pkg:maven/com.example/example-js" {
		t.Errorf("available-at PURL = %q", purl)
	}
}
