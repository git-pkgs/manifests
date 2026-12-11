package manifests

import "testing"

func TestPnpmShrinkwrapIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"shrinkwrap.yaml", "app/shrinkwrap.yaml"} {
		if eco, kind, ok := Identify(path); !ok || eco != "npm" || kind != Lockfile {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}

	result := parseFixture(t, "testdata/npm/pnpm-shrinkwrap/shrinkwrap.yaml", "shrinkwrap.yaml")
	if result.Ecosystem != "npm" || result.Kind != Lockfile {
		t.Errorf("ecosystem, kind = %s, %s", result.Ecosystem, result.Kind)
	}
	purls := make(map[string]bool)
	for _, dep := range result.Dependencies {
		purls[dep.PURL] = true
	}
	for _, want := range []string{
		"pkg:npm/%40babel/helper-compilation-targets@7.17.7",
		"pkg:npm/acorn-jsx@5.1.0",
		"pkg:npm/eslint-config-standard-jsx@6.0.2",
		"pkg:npm/resolve@1.8.1?repository_url=https:%2F%2Fcodeload.github.com%2Fzkochan%2Fnode-resolve%2Ftar.gz%2F75108bc1d196f0cf770c3c7777f349cc4c3373b2",
	} {
		if !purls[want] {
			t.Errorf("missing %s in %v", want, purls)
		}
	}
}
