package maven

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestGradleVersionCatalog(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle-version-catalog/libs.versions.toml")
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&gradleCatalogParser{}).Parse("libs.versions.toml", content)
	if err != nil {
		t.Fatal(err)
	}
	library := func(alias, name, version string) core.Declaration {
		return core.Declaration{Name: name, Version: version, Scope: core.Runtime, Direct: true, Location: "libraries/" + alias}
	}
	plugin := func(alias, id, version string) core.Declaration {
		return core.Declaration{Name: id + ":" + id + ".gradle.plugin", Version: version, Scope: core.Build, Direct: true, Location: "plugins/" + alias}
	}
	want := []core.Declaration{
		library("okhttp", "com.squareup.okhttp3:okhttp", "4.12.0"),
		library("okhttp-logging", "com.squareup.okhttp3:logging-interceptor", "4.12.0"),
		library("kotlin-stdlib", "org.jetbrains.kotlin:kotlin-stdlib", "1.9.24"),
		library("junit", "junit:junit", "4.13.2"),
		library("guava", "com.google.guava:guava", "[32.0, 33.0["),
		library("slf4j-api", "org.slf4j:slf4j-api", "2.0.13"),
		library("jackson-databind", "com.fasterxml.jackson.core:jackson-databind", "2.17.1"),
		library("compose-bom", "androidx.compose:compose-bom", "2024.05.00"),
		library("compose-material3", "androidx.compose.material3:material3", ""),
		library("quoted.alias", "org.example:quoted", "1.0"),
		plugin("android-application", "com.android.application", "8.4.1"),
		plugin("kotlin-jvm", "org.jetbrains.kotlin.jvm", "1.9.24"),
		plugin("detekt", "io.gitlab.arturbosch.detekt", "1.23.6"),
		plugin("compose-compiler", "org.jetbrains.kotlin.plugin.compose", ""),
	}
	if !reflect.DeepEqual(res.Declarations, want) {
		t.Errorf("declarations =\n%+v\nwant\n%+v", res.Declarations, want)
	}
	if len(res.Dependencies) != 0 {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestGradleVersionCatalogEdgeCases(t *testing.T) {
	content := []byte(`[versions]
nested = { ref = "other" }
k = "1.0"

[libraries]
missing-ref = { module = "org.example:missing", version.ref = "absent" }
nested-ref = { module = "org.example:nested", version.ref = "nested" }
strictly-wins = { module = "org.example:strict", version = { strictly = "1.0", require = "1.1", prefer = "1.2" } }
reject-only = { module = "org.example:reject", version = { rejectAll = true } }
no-colon = { module = "org.example" }
no-group = { name = "artifact", version = "1.0" }
too-many = "a:b:c:d"
not-a-table = 42
dotted.module = "org.example:dotted"
dotted.version.ref = "k"

[libraries.tabled]
group = "org.example"
name = "tabled"
version = "2.0"

[plugins]
no-id = { version = "1.0" }
empty = ""
p.id = "org.example.p"
p.version = "3"
`)
	res, err := (&gradleCatalogParser{}).Parse("libs.versions.toml", content)
	if err != nil {
		t.Fatal(err)
	}
	// Malformed coordinates are skipped; unresolvable versions are left empty.
	want := []core.Declaration{
		{Name: "org.example:missing", Scope: core.Runtime, Direct: true, Location: "libraries/missing-ref"},
		{Name: "org.example:nested", Scope: core.Runtime, Direct: true, Location: "libraries/nested-ref"},
		{Name: "org.example:strict", Version: "1.0", Scope: core.Runtime, Direct: true, Location: "libraries/strictly-wins"},
		{Name: "org.example:reject", Scope: core.Runtime, Direct: true, Location: "libraries/reject-only"},
		{Name: "org.example:dotted", Version: "1.0", Scope: core.Runtime, Direct: true, Location: "libraries/dotted"},
		{Name: "org.example:tabled", Version: "2.0", Scope: core.Runtime, Direct: true, Location: "libraries/tabled"},
		{Name: "org.example.p:org.example.p.gradle.plugin", Version: "3", Scope: core.Build, Direct: true, Location: "plugins/p"},
	}
	if !reflect.DeepEqual(res.Declarations, want) {
		t.Errorf("declarations =\n%+v\nwant\n%+v", res.Declarations, want)
	}
}

func TestGradleVersionCatalogInvalid(t *testing.T) {
	if _, err := (&gradleCatalogParser{}).Parse("libs.versions.toml", []byte("[libraries\n")); err == nil {
		t.Error("expected an error for invalid TOML")
	}
	res, err := (&gradleCatalogParser{}).Parse("libs.versions.toml", nil)
	if err != nil || len(res.Declarations) != 0 {
		t.Errorf("empty file: %+v, %v", res, err)
	}
}
