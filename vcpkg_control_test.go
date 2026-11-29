package manifests

import (
	"os"
	"testing"
)

func TestVcpkgControlParse(t *testing.T) {
	content, err := os.ReadFile("testdata/vcpkg/ports/curl/CONTROL")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ports/curl/CONTROL", "vendor/vcpkg/ports/curl/CONTROL"} {
		t.Run(name, func(t *testing.T) {
			got, err := Parse(name, content)
			if err != nil {
				t.Fatal(err)
			}
			if got.Ecosystem != "vcpkg" || got.Kind != Manifest {
				t.Fatalf("identified as %s %s", got.Ecosystem, got.Kind)
			}
			if got.Name != "curl" || got.Version != "7.68.0" {
				t.Errorf("package = %q %q", got.Name, got.Version)
			}
			if len(got.Dependencies) != 5 || len(got.Declarations) != 5 {
				t.Fatalf("dependencies = %+v", got.Dependencies)
			}
			first := got.Dependencies[0]
			if first.Name != "zlib" || first.Scope != Runtime || first.PURL != "pkg:vcpkg/zlib" {
				t.Errorf("first dependency = %+v", first)
			}
			if declaration := got.Declarations[1]; declaration.PURL != "pkg:vcpkg/nghttp2" || declaration.Scope != Optional {
				t.Errorf("feature declaration = %+v", declaration)
			}
		})
	}
}

func TestVcpkgControlSimilarNamesNotMatched(t *testing.T) {
	for _, name := range []string{"CONTROL", "curl/CONTROL", "ports/CONTROL", "ports/curl/control", "debian/control"} {
		if _, _, ok := Identify(name); ok {
			t.Errorf("%s should not be identified", name)
		}
	}
}
