package npm

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestYarnPnp(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/yarn-pnp/.pnp.cjs")
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&yarnPnpParser{}).Parse(".pnp.cjs", content)
	if err != nil {
		t.Fatal(err)
	}
	// Workspaces and the portal: package are skipped; the virtual react-dom is merged into its base.
	pem := core.Source{Kind: core.SourceGit, Value: "https://github.com/dexus/pem.git", Ref: "71dae3346801dafb5a8bcebcd4c7267fd182666f"}
	leftPad := core.Source{Kind: core.SourceURL, Value: "https://registry.example.com/left-pad/-/left-pad-1.3.0.tgz"}
	want := []core.Dependency{
		{Name: "esbuild-wasm", Version: "0.23.0", DirectKnown: true, Scope: core.Runtime, Direct: true},
		{Name: "js-tokens", Version: "4.0.0", DirectKnown: true, Scope: core.Runtime},
		{Name: "left-pad", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: leftPad},
		{Name: "lodash", Version: "4.17.21", DirectKnown: true, Scope: core.Runtime, Direct: true},
		{Name: "loose-envify", Version: "1.4.0", DirectKnown: true, Scope: core.Runtime},
		{Name: "pem", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: pem},
		{Name: "react", Version: "18.2.0", DirectKnown: true, Scope: core.Runtime},
		{Name: "react-dom", Version: "18.2.0", DirectKnown: true, Scope: core.Runtime, Direct: true},
		{Name: "scheduler", Version: "0.23.0", DirectKnown: true, Scope: core.Runtime},
		{Name: "typescript", Version: "5.4.5", DirectKnown: true, Scope: core.Runtime, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies =\n%+v\nwant\n%+v", res.Dependencies, want)
	}
}

const pnpTestState = `{
  "__info": [],
  "packageRegistryData": [
    [null, [
      [null, {
        "packageLocation": "./",
        "packageDependencies": [
          ["it's", "npm:1.0.0"]
        ],
        "linkType": "SOFT"
      }]
    ]],
    ["it's", [
      ["npm:1.0.0", {
        "packageLocation": "./.yarn/cache/its-npm-1.0.0-0123456789-abcdef0123.zip/node_modules/it's/",
        "packageDependencies": [["it's", "npm:1.0.0"]],
        "linkType": "HARD"
      }]
    ]]
  ]
}`

func TestYarnPnpLayouts(t *testing.T) {
	// Yarn wraps the state in a single-quoted string with escaped quotes, backslashes and line ends.
	literal := ""
	for _, r := range pnpTestState {
		switch r {
		case '\\', '\'':
			literal += `\` + string(r)
		case '\n':
			literal += "\\\r\n"
		default:
			literal += string(r)
		}
	}
	// Yarn 2 and 3.0 embed an object literal with a comma after the last member.
	yarn2State := strings.ReplaceAll(pnpTestState, `"SOFT"`, `"SOFT",`)
	files := map[string]string{
		"yarn 2 .pnp.js":    "function $$SETUP_STATE(hydrateRuntimeState, basePath) {\n  return hydrateRuntimeState(" + yarn2State + ", {basePath: basePath || __dirname});\n}\n",
		"yarn 3.2 .pnp.cjs": "function $$SETUP_STATE(hydrateRuntimeState, basePath) {\n  return hydrateRuntimeState(JSON.parse('" + literal + "'), {basePath: basePath || __dirname});\n}\n",
		"yarn 4 .pnp.cjs":   "const RAW_RUNTIME_STATE =\n'" + literal + "';\n",
		".pnp.data.json":    pnpTestState + "\n",
	}
	want := []core.Dependency{{Name: "it's", Version: "1.0.0", DirectKnown: true, Scope: core.Runtime, Direct: true}}
	for name, content := range files {
		res, err := (&yarnPnpParser{}).Parse(".pnp.cjs", []byte(content))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !reflect.DeepEqual(res.Dependencies, want) {
			t.Errorf("%s: dependencies = %+v", name, res.Dependencies)
		}
	}
}

func TestYarnPnpSplitSetup(t *testing.T) {
	// With pnpEnableInlining: false the state lives in .pnp.data.json.
	content := []byte(`function $$SETUP_STATE(hydrateRuntimeState, basePath) {
  const fs = require('fs');
  const path = require('path');
  const pnpDataFilepath = path.resolve(__dirname, ".pnp.data.json");
  return hydrateRuntimeState(JSON.parse(fs.readFileSync(pnpDataFilepath, 'utf8')), {basePath: basePath || __dirname});
}
`)
	res, err := (&yarnPnpParser{}).Parse(".pnp.cjs", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dependencies) != 0 {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestYarnPnpMalformed(t *testing.T) {
	for name, content := range map[string]string{
		"unterminated": "const RAW_RUNTIME_STATE =\n'{\\\n  \"packageRegistryData\": [\\\n",
		"open literal": "return hydrateRuntimeState({\"packageRegistryData\": [\n",
		"bad json":     "const RAW_RUNTIME_STATE =\n'{\"packageRegistryData\": [[null]]}';\n",
	} {
		if _, err := (&yarnPnpParser{}).Parse(".pnp.cjs", []byte(content)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestPnpDependencyReference(t *testing.T) {
	for reference, want := range map[string]core.Dependency{
		"npm:1.0.0": {Name: "x", Version: "1.0.0", Scope: core.Runtime},
		"npm:1.0.0::__archiveUrl=https%3A%2F%2Fexample.com%2Fx.tgz":           {Name: "x", Version: "1.0.0", Scope: core.Runtime},
		"patch:x@npm%3A2.0.0#~/.yarn/patches/x.patch::version=2.0.0&hash=abc": {Name: "x", Version: "2.0.0", Scope: core.Runtime},
		"git+ssh://git@github.com/user/x.git#workspace=x&commit=abc123":       {Name: "x", Scope: core.Runtime, Source: core.Source{Kind: core.SourceGit, Value: "git+ssh://git@github.com/user/x.git", Ref: "abc123"}},
	} {
		got, ok := pnpDependency("x", reference)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("pnpDependency(%q) = %+v, %v", reference, got, ok)
		}
	}
	for _, reference := range []string{"workspace:.", "link:../x", "portal:../x", "file:../x.tgz::locator=app%40workspace%3A.", "exec:./gen.js", "unknown:1"} {
		if got, ok := pnpDependency("x", reference); ok {
			t.Errorf("pnpDependency(%q) = %+v, want skipped", reference, got)
		}
	}
}
