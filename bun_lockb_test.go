package manifests

import "testing"

func TestBunLockbIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"bun.lockb", "app/bun.lockb"} {
		if eco, kind, ok := Identify(path); !ok || eco != "npm" || kind != Lockfile {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}

	result := parseFixture(t, "testdata/npm/bun-lockb/bun.lockb", "bun.lockb")
	if result.Ecosystem != "npm" || result.Kind != Lockfile {
		t.Errorf("ecosystem, kind = %s, %s", result.Ecosystem, result.Kind)
	}
	purls := make(map[string]bool)
	for _, dep := range result.Dependencies {
		purls[dep.PURL] = true
	}
	for _, want := range []string{
		"pkg:npm/%40sindresorhus/is@4.6.0",
		"pkg:npm/is-number@6.0.0",
		"pkg:npm/is-number@7.0.0",
		"pkg:npm/react@19.0.0-rc.1",
		"pkg:npm/isarray",
	} {
		if !purls[want] {
			t.Errorf("missing %s in %v", want, purls)
		}
	}
}
