package maven

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestDependenciesProperties(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/dependencies-properties/dependencies.properties")
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&dependenciesPropertiesParser{}).Parse("dependencies.properties", content)
	if err != nil {
		t.Fatal(err)
	}
	decl := func(name, version, location string) core.Declaration {
		return core.Declaration{Name: name, Version: version, Scope: core.Runtime, Direct: true, Location: location}
	}
	wantDecls := []core.Declaration{
		decl("javax.activation:activation", "1.1", "activation"),
		decl("org.hsqldb:hsqldb", "2.7.1", "hsql"),
		decl("com.fasterxml.jackson.core:jackson-databind", "2.15.2", "com.fasterxml.jackson.core:jackson-databind"),
		decl("io.dropwizard.metrics5:metrics-core", "5.0.0-rc16", "io.dropwizard.metrics5:metrics-core"),
		decl("org.slf4j:slf4j-api", "2.0.16", "org.slf4j:slf4j-api"),
		decl("jstl:jstl", "1.2", "jstl"),
	}
	if !reflect.DeepEqual(res.Declarations, wantDecls) {
		t.Errorf("declarations =\n%+v\nwant\n%+v", res.Declarations, wantDecls)
	}
	if len(res.Dependencies) != len(wantDecls) {
		t.Fatalf("got %d dependencies: %+v", len(res.Dependencies), res.Dependencies)
	}
	for i, dep := range res.Dependencies {
		want := core.Dependency{Name: wantDecls[i].Name, Version: wantDecls[i].Version, Scope: core.Runtime, Direct: true}
		if !reflect.DeepEqual(dep, want) {
			t.Errorf("dependency %d = %+v, want %+v", i, dep, want)
		}
	}
}

func TestDependenciesPropertiesEdgeCases(t *testing.T) {
	content := []byte("a=g:a:1\r\n" +
		"b=g:a:2\r\n" +
		"  # indented comment=g:c:1\n" +
		"multi=g:\\\n  d:\\\n  3\n" +
		"escaped\\=key=g:e:1\n" +
		"unicode=g:\\u0066:1\n" +
		"g:h = 1.0 \t# note\n" +
		"g:i=\n" +
		"=g:j:1\n" +
		"g:k=g:k:1:jdk8:extra\n" +
		"g:l=1.0:extra\n" +
		"spaced=g:m:1 2\n" +
		"no separator g:n:1\n" +
		"removed=g:p:1\n" +
		"removed=not a coordinate\n" +
		"trailing=g:o:\\\n")
	res, err := (&dependenciesPropertiesParser{}).Parse("libs/devel-dependencies.properties", content)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range res.Declarations {
		got = append(got, d.Location+" "+d.Name+" "+d.Version+" "+string(d.Scope))
	}
	want := []string{
		"a g:a 1 development",
		"b g:a 2 development",
		"multi g:d 3 development",
		"escaped=key g:e 1 development",
		"unicode g:f 1 development",
		"g:h g:h 1.0 development",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("declarations =\n%q\nwant\n%q", got, want)
	}
	// The first declaration of a package wins in Dependencies.
	if len(res.Dependencies) != 5 || res.Dependencies[0].Version != "1" {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestDependenciesPropertiesNotCoordinates(t *testing.T) {
	content := []byte(`repo=https://nexus.example.com:8443/repository
db.url=jdbc:postgresql://localhost:5432/app
built=12:30:45
started=2024:01:02:03
path=C:/tools:bin:1
g$roup:artifact=1.0
group:art@ifact=1.0
group:artifact=1.0/2
name=group:artifact:1.0:jdk/8
`)
	res, err := (&dependenciesPropertiesParser{}).Parse("app-dependencies.properties", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Declarations) != 0 || len(res.Dependencies) != 0 {
		t.Errorf("declarations = %+v", res.Declarations)
	}
}

func TestDependenciesPropertiesScope(t *testing.T) {
	for filename, want := range map[string]core.Scope{
		"dependencies.properties":                  core.Runtime,
		"lib/development/dependencies.properties":  core.Runtime,
		"test-dependencies.properties":             core.Test,
		"Tests-dependencies.properties":            core.Test,
		"devel-dependencies.properties":            core.Development,
		"dev-dependencies.properties":              core.Development,
		"build-dependencies.properties":            core.Build,
		"optional-dependencies.properties":         core.Optional,
		"camel-main-known-dependencies.properties": core.Runtime,
		`C:\src\test-dependencies.properties`:      core.Test,
	} {
		if got := dependenciesPropertiesScope(filename); got != want {
			t.Errorf("dependenciesPropertiesScope(%q) = %q, want %q", filename, got, want)
		}
	}
}

func TestDependenciesPropertiesEmpty(t *testing.T) {
	for _, content := range []string{"", "# only a comment\n", "bundledMavenVersion=3.9.3\n"} {
		res, err := (&dependenciesPropertiesParser{}).Parse("dependencies.properties", []byte(content))
		if err != nil || len(res.Dependencies) != 0 || len(res.Declarations) != 0 {
			t.Errorf("%q: %+v, %v", content, res, err)
		}
	}
}
