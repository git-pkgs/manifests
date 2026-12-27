package manifests

import (
	"os"
	"testing"
)

func TestOSGiManifestIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"META-INF/MANIFEST.MF", "bundles/org.example.ui/META-INF/MANIFEST.MF"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	for _, path := range []string{"MANIFEST.MF", "META-INF/MANIFEST.in", "src/MANIFEST.MF"} {
		if eco, _, ok := Identify(path); ok && eco == "maven" {
			t.Errorf("%s should not be identified as maven", path)
		}
	}

	const path = "testdata/maven/osgi-manifest/META-INF/MANIFEST.MF"
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(path, content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Manifest || got.Name != "org.example.ui.tests" || got.Version != "1.2.0.qualifier" {
		t.Fatalf("got %s %s %s@%s", got.Ecosystem, got.Kind, got.Name, got.Version)
	}
	want := []struct {
		name, version, location string
		scope                   Scope
	}{
		{"org.eclipse.core.runtime", "[3.33.0,4.0.0)", "Require-Bundle/org.eclipse.core.runtime", Runtime},
		{"org.eclipse.ant.core", "[3.7.0,4.0.0)", "Require-Bundle/org.eclipse.ant.core", Optional},
		{"org.eclipse.e4.ui.workbench3", "0.15.0", "Require-Bundle/org.eclipse.e4.ui.workbench3", Runtime},
		{"org.junit", "", "Require-Bundle/org.junit", Runtime},
		{"org.eclipse.jface.databinding", "[1.3.0,2.0.0)", "Require-Bundle/org.eclipse.jface.databinding", Runtime},
		{"org.example.ui", "[1.0.0,2.0.0)", "Fragment-Host/org.example.ui", Runtime},
	}
	if len(got.Dependencies) != len(want) || len(got.Declarations) != len(want) {
		t.Fatalf("got %d dependencies and %d declarations, want %d", len(got.Dependencies), len(got.Declarations), len(want))
	}
	for i, w := range want {
		dep, decl := got.Dependencies[i], got.Declarations[i]
		if dep.Name != w.name || dep.Version != w.version || dep.Scope != w.scope || !dep.Direct || dep.PURL != "" || dep.Ecosystem != "" {
			t.Errorf("dependency %d = %+v, want %s %q %s", i, dep, w.name, w.version, w.scope)
		}
		if decl.Name != w.name || decl.Version != w.version || decl.Scope != w.scope || decl.Location != w.location || decl.PURL != "" {
			t.Errorf("declaration %d = %+v, want %s %q %s at %s", i, decl, w.name, w.version, w.scope, w.location)
		}
	}
}
