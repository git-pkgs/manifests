package maven

import (
	"reflect"
	"testing"
)

func TestOSGiManifestMatcher(t *testing.T) {
	for name, want := range map[string]bool{
		"META-INF/MANIFEST.MF":               true,
		"bundles/a/META-INF/MANIFEST.MF":     true,
		"MANIFEST.MF":                        false,
		"src/MANIFEST.MF":                    false,
		"META-INF/manifest.mf":               false,
		"META-INF/MANIFEST.MF.bak":           false,
		"bundles/a/META-INF/MANIFEST.MF/sub": false,
	} {
		if got := osgiManifestMatcher(name); got != want {
			t.Errorf("osgiManifestMatcher(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestReadManifestMainSection(t *testing.T) {
	content := "\ufeffBundle-SymbolicName: a\r\nRequire-Bundle: b,\r\n c\rrequire-bundle: d\nBroken line\nX-Empty:\n\nRequire-Bundle: e\n"
	want := map[string]string{"bundle-symbolicname": "a", "require-bundle": "d", "x-empty": ""}
	if got := readManifestMainSection(content); !reflect.DeepEqual(got, want) {
		t.Errorf("readManifestMainSection = %q, want %q", got, want)
	}
}

func TestOSGiClauseParts(t *testing.T) {
	name, params := osgiClauseParts(`a.b ; bundle-version:Version="[1.0,2.0)" ; resolution:=optional; x-q="say \"hi\""; flag`)
	want := map[string]string{"bundle-version": "[1.0,2.0)", "resolution:": "optional", "x-q": `say "hi"`}
	if name != "a.b" || !reflect.DeepEqual(params, want) {
		t.Errorf("osgiClauseParts = %q, %q", name, params)
	}
	if got := splitOSGi(`a;v="[1,2)", ,b;q="x\",y"`, ','); !reflect.DeepEqual(got, []string{`a;v="[1,2)"`, `b;q="x\",y"`}) {
		t.Errorf("splitOSGi = %q", got)
	}
}

func TestOSGiManifestParse(t *testing.T) {
	for _, content := range []string{
		"Manifest-Version: 1.0\nMain-Class: org.example.Main\nRequire-Bundle: a\n",
		"Bundle-SymbolicName: not a name\nRequire-Bundle: a\n",
		"",
	} {
		res, err := (&osgiManifestParser{}).Parse("META-INF/MANIFEST.MF", []byte(content))
		if err != nil || res.Name != "" || res.Dependencies != nil || res.Declarations != nil {
			t.Errorf("Parse(%q) = %+v, %v", content, res, err)
		}
	}

	res, err := (&osgiManifestParser{}).Parse("META-INF/MANIFEST.MF", []byte(
		"Bundle-SymbolicName: a\nRequire-Bundle: b;bundle-version=1.0,b;bundle-version=2.0,\"c\",d e,f..g,-h_1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Declarations) != 3 || len(res.Dependencies) != 2 || res.Dependencies[0].Version != "1.0" || res.Dependencies[1].Name != "-h_1" {
		t.Errorf("declarations %+v, dependencies %+v", res.Declarations, res.Dependencies)
	}
	var locations []string
	for _, declaration := range res.Declarations {
		locations = append(locations, declaration.Location)
	}
	if want := []string{"Require-Bundle/b", "Require-Bundle/b/2", "Require-Bundle/-h_1"}; !reflect.DeepEqual(locations, want) {
		t.Errorf("locations = %q, want %q", locations, want)
	}
}
