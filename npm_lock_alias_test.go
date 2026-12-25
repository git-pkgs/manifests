package manifests

import (
	"os"
	"testing"
)

func TestPackageLockAliasPURL(t *testing.T) {
	issue := []byte(`{"name":"app","lockfileVersion":3,"packages":{"":{"name":"app","dependencies":{"my-lodash":"npm:lodash@^4.17.21"}},"node_modules/my-lodash":{"name":"lodash","version":"4.17.21","resolved":"https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz"}}}`)
	fixture, err := os.ReadFile("testdata/npm/npm-lockfile-alias/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		filename string
		content  []byte
	}{
		{"compact", "package-lock.json", issue},
		{"npm formatted", "package-lock.json", fixture},
		{"shrinkwrap", "npm-shrinkwrap.json", fixture},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.filename, tc.content)
			if err != nil {
				t.Fatal(err)
			}
			purls := make(map[string]bool)
			for _, dep := range got.Dependencies {
				purls[dep.PURL] = true
				if dep.Name == "my-lodash" || dep.Name == "scoped-alias" {
					t.Errorf("alias reported under its install name: %+v", dep)
				}
			}
			if !purls["pkg:npm/lodash@4.17.21"] {
				t.Errorf("missing pkg:npm/lodash@4.17.21 in %v", purls)
			}
		})
	}
}

func TestPackageLockWorkspaceFolderPURL(t *testing.T) {
	content := []byte(`{
  "name": "root",
  "lockfileVersion": 3,
  "packages": {
    "": { "name": "root", "workspaces": ["packages/*"] },
    "node_modules/foo": { "resolved": "packages/foo", "link": true },
    "packages/foo": { "name": "foo", "version": "1.0.0" }
  }
}`)
	got, err := Parse("package-lock.json", content)
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range got.Dependencies {
		if dep.PURL == "pkg:npm/foo@1.0.0" || dep.Name == "packages" {
			t.Errorf("workspace folder reported as a registry package: %+v", dep)
		}
	}
	if len(got.Dependencies) != 1 || got.Dependencies[0].Name != "foo" {
		t.Errorf("dependencies = %+v", got.Dependencies)
	}
}
