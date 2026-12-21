package manifests

import "testing"

func TestSameNameExtrasParity(t *testing.T) {
	r, err := Parse("setup.py", []byte("from setuptools import setup\nextras_require = {'test': ['pytest']}\nsetup(extras_require=extras_require)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Dependencies) != 1 || r.Dependencies[0].Name != "pytest" || r.Dependencies[0].Scope != Test {
		t.Fatalf("want pytest in test scope, got %+v", r.Dependencies)
	}
	if r.ExtractionStatus != ExtractionPartial || len(r.Diagnostics) != 1 || r.Diagnostics[0].Location != "extras_require" {
		t.Fatalf("want partial with an extras_require diagnostic, got %q and %+v", r.ExtractionStatus, r.Diagnostics)
	}
}
