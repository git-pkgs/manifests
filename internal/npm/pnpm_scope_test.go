package npm

import (
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

const pnpmScopeHead = `lockfileVersion: "9.0"
importers:
`

func TestPnpmLockV9ResolvedScope(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		lock string
		want map[string]core.Scope
	}{
		"a devDependency in one workspace": {
			pnpmScopeHead + `  .: {}
  packages/app:
    devDependencies:
      eslint:
        specifier: ^9
        version: 9.0.0
packages:
  eslint@9.0.0:
    resolution: {integrity: sha512-abc}
snapshots:
  eslint@9.0.0: {}
`,
			map[string]core.Scope{"eslint@9.0.0": core.Development},
		},
		"another workspace needs it at runtime": {
			pnpmScopeHead + `  packages/app:
    devDependencies:
      eslint:
        specifier: ^9
        version: 9.0.0
  packages/lib:
    dependencies:
      eslint:
        specifier: ^9
        version: 9.0.0
packages:
  eslint@9.0.0:
    resolution: {integrity: sha512-abc}
snapshots:
  eslint@9.0.0: {}
`,
			map[string]core.Scope{"eslint@9.0.0": core.Runtime},
		},
		"the dependencies of a dev dependency": {
			pnpmScopeHead + `  .:
    devDependencies:
      eslint:
        specifier: ^9
        version: 9.0.0
packages:
  eslint@9.0.0:
    resolution: {integrity: sha512-abc}
  chalk@4.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  eslint@9.0.0:
    dependencies:
      chalk: 4.0.0
  chalk@4.0.0: {}
`,
			map[string]core.Scope{"eslint@9.0.0": core.Development, "chalk@4.0.0": core.Development},
		},
		"a package a runtime dependency also needs": {
			pnpmScopeHead + `  .:
    dependencies:
      lib:
        specifier: ^1
        version: 1.0.0
    devDependencies:
      eslint:
        specifier: ^9
        version: 9.0.0
packages:
  eslint@9.0.0:
    resolution: {integrity: sha512-abc}
  lib@1.0.0:
    resolution: {integrity: sha512-ghi}
  chalk@4.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  eslint@9.0.0:
    dependencies:
      chalk: 4.0.0
  lib@1.0.0:
    dependencies:
      chalk: 4.0.0
  chalk@4.0.0: {}
`,
			map[string]core.Scope{"eslint@9.0.0": core.Development, "lib@1.0.0": core.Runtime, "chalk@4.0.0": core.Runtime},
		},
		"a snapshot key with a peer suffix": {
			pnpmScopeHead + `  .:
    devDependencies:
      eslint:
        specifier: ^9
        version: 9.0.0(jiti@1.0.0)
packages:
  eslint@9.0.0:
    resolution: {integrity: sha512-abc}
  chalk@4.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  eslint@9.0.0(jiti@1.0.0):
    dependencies:
      chalk: 4.0.0
  chalk@4.0.0: {}
`,
			map[string]core.Scope{"eslint@9.0.0": core.Development, "chalk@4.0.0": core.Development},
		},
		"an alias edge": {
			pnpmScopeHead + `  .:
    devDependencies:
      tool:
        specifier: ^1
        version: 1.0.0
packages:
  tool@1.0.0:
    resolution: {integrity: sha512-abc}
  zod@3.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  tool@1.0.0:
    dependencies:
      alias-zod: zod@3.0.0
  zod@3.0.0: {}
`,
			map[string]core.Scope{"tool@1.0.0": core.Development, "zod@3.0.0": core.Development},
		},
		"a cycle among dev dependencies": {
			pnpmScopeHead + `  .:
    devDependencies:
      a:
        specifier: ^1
        version: 1.0.0
packages:
  a@1.0.0:
    resolution: {integrity: sha512-abc}
  b@1.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  a@1.0.0:
    dependencies:
      b: 1.0.0
  b@1.0.0:
    dependencies:
      a: 1.0.0
`,
			map[string]core.Scope{"a@1.0.0": core.Development, "b@1.0.0": core.Development},
		},
		"optional dependencies of a dev dependency and a workspace link": {
			pnpmScopeHead + `  .:
    devDependencies:
      a:
        specifier: ^1
        version: 1.0.0
packages:
  a@1.0.0:
    resolution: {integrity: sha512-abc}
  fsevents@2.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  a@1.0.0:
    dependencies:
      local: link:../local
    optionalDependencies:
      fsevents: 2.0.0
  fsevents@2.0.0: {}
`,
			map[string]core.Scope{"a@1.0.0": core.Development, "fsevents@2.0.0": core.Development},
		},
		"transitivePeerDependencies are not edges": {
			pnpmScopeHead + `  .:
    dependencies:
      lib:
        specifier: ^1
        version: 1.0.0
    devDependencies:
      chalk:
        specifier: ^4
        version: 4.0.0
packages:
  lib@1.0.0:
    resolution: {integrity: sha512-abc}
  chalk@4.0.0:
    resolution: {integrity: sha512-def}
snapshots:
  lib@1.0.0:
    transitivePeerDependencies:
      - chalk
  chalk@4.0.0: {}
`,
			map[string]core.Scope{"lib@1.0.0": core.Runtime, "chalk@4.0.0": core.Development},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			result, err := (&pnpmLockParser{}).Parse("pnpm-lock.yaml", []byte(tc.lock))
			if err != nil {
				t.Fatal(err)
			}
			got := make(map[string]core.Scope)
			for _, dep := range result.Dependencies {
				got[dep.Name+"@"+dep.Version] = dep.Scope
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("%s scope = %q, want %q (all: %v)", key, got[key], want, got)
				}
			}
		})
	}
}
