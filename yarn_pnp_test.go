package manifests

import "testing"

func TestYarnPnpIdentifyAndParse(t *testing.T) {
	for _, path := range []string{".pnp.cjs", "app/.pnp.cjs", ".pnp.js", ".pnp.data.json"} {
		if eco, kind, ok := Identify(path); !ok || eco != "npm" || kind != Lockfile {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}

	result := parseFixture(t, "testdata/npm/yarn-pnp/.pnp.cjs", ".pnp.cjs")
	if result.Ecosystem != "npm" || result.Kind != Lockfile {
		t.Errorf("ecosystem, kind = %s, %s", result.Ecosystem, result.Kind)
	}
	purls := make(map[string]bool)
	for _, dep := range result.Dependencies {
		purls[dep.PURL] = true
	}
	for _, want := range []string{
		"pkg:npm/esbuild-wasm@0.23.0",
		"pkg:npm/react-dom@18.2.0",
		"pkg:npm/typescript@5.4.5",
		"pkg:npm/pem",
	} {
		if !purls[want] {
			t.Errorf("missing %s in %v", want, purls)
		}
	}
}
