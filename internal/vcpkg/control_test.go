package vcpkg

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parseControlFixture(t *testing.T, fixture string) *core.Result {
	t.Helper()
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&controlParser{}).Parse("CONTROL", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return res
}

func TestControlCurl(t *testing.T) {
	res := parseControlFixture(t, "../../testdata/vcpkg/ports/curl/CONTROL")
	if res.Name != "curl" || res.Version != "7.68.0" {
		t.Errorf("package = %q %q", res.Name, res.Version)
	}

	want := []core.Dependency{
		{Name: "zlib", Scope: core.Runtime, Direct: true},
		{Name: "nghttp2", Scope: core.Optional, Direct: true},
		{Name: "libssh2", Scope: core.Optional, Direct: true},
		{Name: "openssl", Scope: core.Optional, Direct: true},
		{Name: "c-ares", Scope: core.Optional, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	wantLocations := []string{
		"Build-Depends/zlib",
		"Feature/http2/Build-Depends/nghttp2",
		"Feature/ssh/Build-Depends/libssh2",
		"Feature/openssl/Build-Depends/openssl",
		"Feature/c-ares/Build-Depends/c-ares",
	}
	var locations []string
	for _, declaration := range res.Declarations {
		locations = append(locations, declaration.Location)
	}
	if !reflect.DeepEqual(locations, wantLocations) {
		t.Errorf("locations = %v", locations)
	}
}

func TestControlWrappedFields(t *testing.T) {
	res := parseControlFixture(t, "../../testdata/vcpkg/ports/example/CONTROL")
	if res.Name != "example" || res.Version != "2.1.0" {
		t.Errorf("package = %q %q", res.Name, res.Version)
	}

	want := []core.Dependency{
		{Name: "boost-filesystem", Scope: core.Runtime, Direct: true, Marker: "!uwp"},
		{Name: "boost-system", Scope: core.Runtime, Direct: true, Marker: "!uwp"},
		{Name: "fmt", Scope: core.Runtime, Direct: true},
		{Name: "zlib", Scope: core.Runtime, Direct: true, Marker: "windows"},
		{Name: "zlib", Scope: core.Runtime, Direct: true, Marker: "linux"},
		{Name: "gtest", Scope: core.Optional, Direct: true, Extras: []string{"core", "gmock"}, Marker: "!uwp&!arm"},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	if len(res.Declarations) != len(want) {
		t.Fatalf("declarations = %+v", res.Declarations)
	}
	if got := res.Declarations[4]; got.Location != "Build-Depends/zlib/2" || got.Requirement != "zlib (linux)" {
		t.Errorf("repeated declaration = %+v", got)
	}
	if got := res.Declarations[5]; got.Location != "Feature/tests/Build-Depends/gtest" || got.Requirement != "gtest[core,gmock] (!uwp&!arm)" {
		t.Errorf("feature declaration = %+v", got)
	}
}

func TestControlCRLF(t *testing.T) {
	content := "Source: zlib-user\r\nVersion: 1.0\r\nBuild-Depends: zlib,\r\n  bzip2 (windows)\r\n\r\nFeature: lzma\r\nBuild-Depends: liblzma\r\n"
	res, err := (&controlParser{}).Parse("CONTROL", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{
		{Name: "zlib", Scope: core.Runtime, Direct: true},
		{Name: "bzip2", Scope: core.Runtime, Direct: true, Marker: "windows"},
		{Name: "liblzma", Scope: core.Optional, Direct: true},
	}
	if res.Version != "1.0" || !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("result = %q %+v", res.Version, res.Dependencies)
	}
}

func TestControlEmptyAndMalformed(t *testing.T) {
	res, err := (&controlParser{}).Parse("CONTROL", []byte("\n# only a comment\n"))
	if err != nil || res.Name != "" || len(res.Dependencies) != 0 {
		t.Errorf("empty file = %+v, %v", res, err)
	}

	content := strings.Join([]string{
		"Source: broken",
		"not a field",
		"Build-Depends: good, [nofeature], bad name, unclosed[core (windows), open (windows",
	}, "\n")
	res, err = (&controlParser{}).Parse("CONTROL", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, dep := range res.Dependencies {
		names = append(names, dep.Name)
	}
	if !reflect.DeepEqual(names, []string{"good"}) {
		t.Errorf("names = %v", names)
	}
}

func TestControlMatch(t *testing.T) {
	for name, want := range map[string]bool{
		"ports/curl/CONTROL":             true,
		"vcpkg/ports/zlib/CONTROL":       true,
		"CONTROL":                        false,
		"curl/CONTROL":                   false,
		"ports/CONTROL":                  false,
		"ports/curl/sub/CONTROL":         false,
		"ports/curl/control":             false,
		"myports/curl/CONTROL":           false,
		"ports/curl/CONTROL.bak":         false,
		"debian/ports/curl/CONTROL.orig": false,
	} {
		if got := controlMatch(name); got != want {
			t.Errorf("controlMatch(%q) = %v, want %v", name, got, want)
		}
	}
}
