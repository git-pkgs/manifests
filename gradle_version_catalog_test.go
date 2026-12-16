package manifests

import (
	"os"
	"testing"
)

func TestGradleVersionCatalogIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"gradle/libs.versions.toml", "libs.versions.toml", "gradle/test-libs.versions.toml"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	if _, _, ok := Identify("versions.toml"); ok {
		t.Error("versions.toml should not be identified")
	}

	content, err := os.ReadFile("testdata/maven/gradle-version-catalog/libs.versions.toml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("gradle/libs.versions.toml", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Manifest || len(got.Dependencies) != 0 || len(got.Declarations) != 14 {
		t.Fatalf("got %s %s with %d dependencies and %d declarations", got.Ecosystem, got.Kind, len(got.Dependencies), len(got.Declarations))
	}
	for index, want := range map[int]string{
		0:  "pkg:maven/com.squareup.okhttp3/okhttp",
		8:  "pkg:maven/androidx.compose.material3/material3",
		10: "pkg:maven/com.android.application/com.android.application.gradle.plugin",
	} {
		if purl := got.Declarations[index].PURL; purl != want {
			t.Errorf("declaration %d PURL = %q, want %q", index, purl, want)
		}
	}
}
