package manifests

import "testing"

// pnpm 10.9+ writes "jsr:<range>" (or "jsr:@scope/name@<range>" for an alias)
// into package.json and installs the package from JSR, so the entry should get
// the identity the same package gets in deno.json.
func TestPackageJSONJSRSpecs(t *testing.T) {
	deno, err := Parse("deno.json", []byte(`{"imports":{"@luca/cases":"jsr:@luca/cases@^1.0.1"}}`))
	if err != nil || len(deno.Dependencies) != 1 {
		t.Fatalf("deno.json: %v, %d dependencies", err, len(deno.Dependencies))
	}
	denoDep := deno.Dependencies[0]

	tests := []struct {
		spec, ecosystem, purl string
	}{
		{`"@luca/cases":"jsr:^1.0.1"`, denoDep.Ecosystem, denoDep.PURL},
		{`"cases":"jsr:@luca/cases@^1.0.1"`, denoDep.Ecosystem, denoDep.PURL},
		{`"@luca/cases":"^1.0.1"`, "npm", "pkg:npm/%40luca/cases"},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			result, err := Parse("package.json", []byte(`{"dependencies":{`+tt.spec+`}}`))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 1 || len(result.Declarations) != 1 {
				t.Fatalf("got %d dependencies, %d declarations", len(result.Dependencies), len(result.Declarations))
			}
			dep, decl := result.Dependencies[0], result.Declarations[0]
			if dep.Name != "@luca/cases" || dep.Version != "^1.0.1" || dep.Ecosystem != tt.ecosystem || dep.PURL != tt.purl {
				t.Errorf("dependency %q %q %q %q; want @luca/cases ^1.0.1 %q %q",
					dep.Name, dep.Version, dep.Ecosystem, dep.PURL, tt.ecosystem, tt.purl)
			}
			if decl.Name != dep.Name || decl.Version != dep.Version || decl.Ecosystem != dep.Ecosystem || decl.PURL != dep.PURL {
				t.Errorf("declaration %+v does not match dependency %+v", decl, dep)
			}
		})
	}
}
