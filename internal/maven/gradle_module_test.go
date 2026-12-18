package maven

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestGradleModule(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle-module/example-1.0.0.module")
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&gradleModuleParser{}).Parse("example-1.0.0.module", content)
	if err != nil {
		t.Fatal(err)
	}
	if res.Name != "com.example:example" || res.Version != "1.0.0" {
		t.Errorf("component = %q %q", res.Name, res.Version)
	}

	wantDeps := []core.Dependency{
		{Name: "com.squareup.okio:okio", Version: "3.6.0", Scope: core.Runtime, Direct: true},
		{Name: "com.fasterxml.jackson:jackson-bom", Version: "2.18.1", Scope: core.Runtime, Direct: true},
		{Name: "org.slf4j:slf4j-api", Version: "[2.0,3.0)", Scope: core.Runtime, Direct: true},
		{Name: "com.example:shared", Version: "1.2.0", Scope: core.Runtime, Direct: true},
		{Name: "com.example:unversioned", Scope: core.Runtime, Direct: true},
		{Name: "org.junit.jupiter:junit-jupiter-api", Version: "5.11.3", Scope: core.Test, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, wantDeps) {
		t.Errorf("dependencies =\n%+v\nwant\n%+v", res.Dependencies, wantDeps)
	}

	const api, runtime, fixtures = "variants/apiElements/", "variants/runtimeElements/", "variants/testFixturesRuntimeElements/"
	wantDecls := []core.Declaration{
		{Name: "com.squareup.okio:okio", Version: "3.6.0", Scope: core.Runtime, Direct: true, Location: api + "dependencies/com.squareup.okio:okio"},
		{Name: "com.fasterxml.jackson:jackson-bom", Version: "2.18.1", Scope: core.Runtime, Direct: true, Location: api + "dependencies/com.fasterxml.jackson:jackson-bom"},
		{Name: "org.jetbrains.kotlin:kotlin-stdlib-jdk8", Version: "1.8.0", Scope: core.Runtime, Direct: true, Location: api + "dependencyConstraints/org.jetbrains.kotlin:kotlin-stdlib-jdk8"},
		{Name: "commons-logging:commons-logging", Scope: core.Runtime, Direct: true, Location: api + "dependencyConstraints/commons-logging:commons-logging"},
		{Name: "com.squareup.okio:okio", Version: "3.6.0", Scope: core.Runtime, Direct: true, Location: runtime + "dependencies/com.squareup.okio:okio"},
		{Name: "org.slf4j:slf4j-api", Version: "[2.0,3.0)", Scope: core.Runtime, Direct: true, Location: runtime + "dependencies/org.slf4j:slf4j-api"},
		{Name: "com.example:shared", Version: "1.2.0", Scope: core.Runtime, Direct: true, Location: runtime + "dependencies/com.example:shared:com.example:shared-test-fixtures"},
		{Name: "com.example:unversioned", Scope: core.Runtime, Direct: true, Location: runtime + "dependencies/com.example:unversioned"},
		{Name: "org.junit.jupiter:junit-jupiter-api", Version: "5.11.3", Scope: core.Test, Direct: true, Location: fixtures + "dependencies/org.junit.jupiter:junit-jupiter-api"},
		{Name: "com.squareup.okio:okio", Version: "3.6.0", Scope: core.Test, Direct: true, Location: fixtures + "dependencies/com.squareup.okio:okio"},
		{Name: "com.example:example-js", Version: "1.0.0", Scope: core.Runtime, Direct: true, Location: "variants/jsApiElements-published/available-at/com.example:example-js"},
	}
	if !reflect.DeepEqual(res.Declarations, wantDecls) {
		t.Errorf("declarations =\n%+v\nwant\n%+v", res.Declarations, wantDecls)
	}
}

func TestGradleModuleEdgeCases(t *testing.T) {
	content := []byte(`{
  "formatVersion": "1.1",
  "component": {"url": "../../root/1.0/root-1.0.module", "group": "com.example", "module": "root", "version": "1.0"},
  "variants": [
    {"name": "testFixturesApiElements", "dependencies": [{"group": "org.example", "module": "both", "version": {"requires": "1"}}]},
    {"name": "runtime elements", "dependencies": [
      {"group": "org.example", "module": "both", "version": {"requires": "2"}},
      {"module": "no-group", "version": {"requires": "1"}},
      {"group": "org.example", "version": {"requires": "1"}}
    ]},
    {"name": "bad", "available-at": {"url": "x.module", "module": "no-group"}}
  ]
}`)
	res, err := (&gradleModuleParser{}).Parse("part-1.0.module", content)
	if err != nil {
		t.Fatal(err)
	}
	// A component url names the root component, not this file.
	if res.Name != "" || res.Version != "" {
		t.Errorf("component = %q %q, want empty", res.Name, res.Version)
	}
	wantDeps := []core.Dependency{{Name: "org.example:both", Version: "1", Scope: core.Runtime, Direct: true}}
	if !reflect.DeepEqual(res.Dependencies, wantDeps) {
		t.Errorf("dependencies = %+v, want %+v", res.Dependencies, wantDeps)
	}
	wantDecls := []core.Declaration{
		{Name: "org.example:both", Version: "1", Scope: core.Test, Direct: true, Location: "variants/testFixturesApiElements/dependencies/org.example:both"},
		{Name: "org.example:both", Version: "2", Scope: core.Runtime, Direct: true, Location: "variants/runtime%20elements/dependencies/org.example:both"},
	}
	if !reflect.DeepEqual(res.Declarations, wantDecls) {
		t.Errorf("declarations =\n%+v\nwant\n%+v", res.Declarations, wantDecls)
	}
}

func TestGradleModuleInvalid(t *testing.T) {
	for name, content := range map[string]string{
		"invalid json":           `{"formatVersion": `,
		"missing formatVersion":  `{"component": {"group": "g", "module": "m"}, "variants": []}`,
		"drupal module php file": "<?php\nfunction example_help() {}\n",
	} {
		if _, err := (&gradleModuleParser{}).Parse("example-1.0.module", []byte(content)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestGradleModuleMatcher(t *testing.T) {
	for name, want := range map[string]bool{
		"okhttp-4.12.0.module": true,
		"com/google/guava/guava/33.3.1-jre/guava-33.3.1-jre.module": true,
		"build/publications/maven/module.json":                      true,
		"lib/build/publications/release/module.json":                true,
		"modules/views_ui/views_ui.module":                          false,
		"example.module":                                            false,
		"-1.0.module":                                               false,
		"module.json":                                               false,
		"src/module.json":                                           false,
		"okhttp-4.12.0.pom":                                         false,
	} {
		if got := gradleModuleMatcher(name); got != want {
			t.Errorf("gradleModuleMatcher(%q) = %v, want %v", name, got, want)
		}
	}
}
