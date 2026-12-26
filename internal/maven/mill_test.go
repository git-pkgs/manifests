package maven

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/git-pkgs/manifests/internal/core"
)

type millDep struct {
	name    string
	version string
	scope   core.Scope
}

func parseMill(t *testing.T, filename, content string) []millDep {
	t.Helper()
	result, err := (&millParser{}).Parse(filename, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	var got []millDep
	for _, dep := range result.Dependencies {
		if !dep.Direct || !dep.DirectKnown {
			t.Errorf("%s is not marked as a known direct dependency", dep.Name)
		}
		got = append(got, millDep{dep.Name, dep.Version, dep.Scope})
	}
	sort.Slice(got, func(i, j int) bool {
		a, b := got[i], got[j]
		if a.name != b.name {
			return a.name < b.name
		}
		if a.scope != b.scope {
			return a.scope < b.scope
		}
		return a.version < b.version
	})
	return got
}

func TestMillRealBuildMill(t *testing.T) {
	// build.mill of com-lihaoyi/mainargs, see testdata/maven/mill/SOURCES.txt.
	content, err := os.ReadFile("../../testdata/maven/mill/mainargs.build.mill")
	if err != nil {
		t.Fatal(err)
	}
	want := []millDep{
		// scalacPluginMvnDeps, and compileMvnDeps for the same artifact
		{"com.lihaoyi:acyclic", "0.3.18", core.Build},
		{"com.lihaoyi:acyclic", "0.3.18", core.Optional},
		// object example.custom, then object test extends ScalaTests with CommonTestModule
		{"com.lihaoyi:os-lib", "0.10.3", core.Runtime},
		{"com.lihaoyi:os-lib", "0.10.3", core.Test},
		{"com.lihaoyi:utest", "0.8.3", core.Test},
		{"org.scala-lang.modules:scala-collection-compat", "2.12.0", core.Runtime},
		// $crossScalaVersion is not a string val, so there is no version
		{"org.scala-lang:scala-reflect", "", core.Optional},
	}
	if got := parseMill(t, "build.mill", string(content)); !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies =\n%v\nwant\n%v", got, want)
	}
}

func TestMillRealBuildSc(t *testing.T) {
	// build.sc of com-lihaoyi/fansi 0.4.0 uses ivy"..." and an import $ivy plugin.
	content, err := os.ReadFile("../../testdata/maven/mill/fansi.build.sc")
	if err != nil {
		t.Fatal(err)
	}
	want := []millDep{
		{"com.lihaoyi:sourcecode", "0.3.0", core.Runtime},
		{"com.lihaoyi:utest", "0.8.0", core.Test},
	}
	if got := parseMill(t, "build.sc", string(content)); !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies =\n%v\nwant\n%v", got, want)
	}
}

func TestMillDependencies(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    []millDep
	}{
		"ivy and mvn literals": {
			`def ivyDeps = Agg(ivy"org.typelevel::cats-core:2.12.0", mvn"com.google.guava:guava:33.2.1-jre")`,
			[]millDep{
				{"com.google.guava:guava", "33.2.1-jre", core.Runtime},
				{"org.typelevel:cats-core", "2.12.0", core.Runtime},
			},
		},
		"cross and platform separators": {
			`def mvnDeps = Seq(mvn"a:::full:1", mvn"b::name::2", mvn"c::name:3")`,
			[]millDep{
				{"a:full", "1", core.Runtime},
				{"b:name", "2", core.Runtime},
				{"c:name", "3", core.Runtime},
			},
		},
		"attributes after the version": {
			`def ivyDeps = Agg(ivy"org:lib:1.0;classifier=tests;exclude=a:b")`,
			[]millDep{{"org:lib", "1.0", core.Runtime}},
		},
		"no version": {
			`def mvnDeps = Seq(mvn"org:managed")`,
			[]millDep{{"org:managed", "", core.Runtime}},
		},
		"scopes from the enclosing def": {
			`
def ivyDeps = Agg(ivy"a:run:1")
def compileIvyDeps = Agg(ivy"a:compile:1")
def runIvyDeps = Agg(ivy"a:runtime:1")
def scalacPluginIvyDeps = Agg(ivy"a:plugin:1")
def bomIvyDeps = Agg(ivy"a:bom:1")`,
			[]millDep{
				{"a:compile", "1", core.Optional},
				{"a:plugin", "1", core.Build},
				{"a:run", "1", core.Runtime},
				{"a:runtime", "1", core.Runtime},
			},
		},
		"test modules": {
			`
object app extends ScalaModule {
  def ivyDeps = Agg(ivy"a:app:1")
  object test extends ScalaTests {
    def ivyDeps = Agg(ivy"a:unit:1")
  }
  object it extends Module with TestModule.Junit4 {
    def ivyDeps = Agg(ivy"a:it:1")
  }
  class Spec(val x: Int) extends JavaTests {
    def ivyDeps = Agg(ivy"a:spec:1")
  }
}
trait SharedTestModule extends ScalaModule {
  def ivyDeps = Agg(ivy"a:shared:1")
}
def ivyDeps = Agg(ivy"a:after:1")`,
			[]millDep{
				{"a:after", "1", core.Runtime},
				{"a:app", "1", core.Runtime},
				{"a:it", "1", core.Test},
				{"a:shared", "1", core.Test},
				{"a:spec", "1", core.Test},
				{"a:unit", "1", core.Test},
			},
		},
		"comments": {
			"// def ivyDeps = Agg(ivy\"a:line:1\")\n/* ivy\"a:block:1\" */\ndef ivyDeps = Agg(ivy\"a:real:1\") // ivy\"a:trailing:1\"\n",
			[]millDep{{"a:real", "1", core.Runtime}},
		},
		"strings that look like comments or braces": {
			`
val url = "https://example.org/}{"
object x extends ScalaTests {
  def note = "}"
  def ivyDeps = Agg(ivy"a:inside:1")
}
def raw = s"${url}/}"
def ivyDeps = Agg(ivy"a:outside:1")`,
			[]millDep{
				{"a:inside", "1", core.Test},
				{"a:outside", "1", core.Runtime},
			},
		},
		"versions from string vals": {
			`
val cats = "2.12.0"
val twice = "1"
val twice = "2"
def ivyDeps = Agg(ivy"a:braced:${cats}", ivy"a:plain:$cats", ivy"a:twice:${twice}", ivy"a:expr:${cats.toString}")`,
			[]millDep{
				{"a:braced", "2.12.0", core.Runtime},
				{"a:expr", "", core.Runtime},
				{"a:plain", "2.12.0", core.Runtime},
				{"a:twice", "", core.Runtime},
			},
		},
		"expression with quotes inside an interpolation": {
			`def ivyDeps = Agg(ivy"a:xml:${if (v().startsWith("2.11.")) "}" else "2.1.0"}", ivy"a:after:1")`,
			[]millDep{
				{"a:after", "1", core.Runtime},
				{"a:xml", "", core.Runtime},
			},
		},
		"unresolved group or artifact": {
			`def ivyDeps = Agg(ivy"$org:lib:1", ivy"a:$lib:1", ivy"a:ok:1")`,
			[]millDep{{"a:ok", "1", core.Runtime}},
		},
		"the same dependency twice": {
			`def ivyDeps = Agg(ivy"a:lib:1", ivy"a:lib:1")`,
			[]millDep{{"a:lib", "1", core.Runtime}},
		},
		"depManagement pins are not dependencies": {
			`
object bar extends JavaModule {
  def depManagement = Seq(mvn"io.grpc:grpc-protobuf:1.67.1", mvn"com.google.protobuf:protobuf-java:4.28.3")
  def mvnDeps = Seq(mvn"io.grpc:grpc-protobuf")
}`,
			[]millDep{{"io.grpc:grpc-protobuf", "", core.Runtime}},
		},
		"the previous release for MiMa is not a dependency": {
			`
def ivyDeps = Agg(ivy"com.lihaoyi::fansi:0.4.0")
def mimaPreviousArtifacts = Agg(ivy"com.lihaoyi::fansi:0.3.0")`,
			[]millDep{{"com.lihaoyi:fansi", "0.4.0", core.Runtime}},
		},
		"a val inside a bom def keeps the def": {
			`
def bomMvnDeps = Task {
  val v = "1"
  Seq(mvn"a:bom:1")
}`,
			nil,
		},
		"a val inside compile and plugin defs keeps their scope": {
			`
def compileMvnDeps = Task {
  val v = "1"
  Seq(mvn"a:opt:1")
}
def scalacPluginMvnDeps = Task {
  def v = "1"
  Seq(mvn"a:plug:1")
}`,
			[]millDep{
				{"a:opt", "1", core.Optional},
				{"a:plug", "1", core.Build},
			},
		},
		"a def ends with the object that holds it": {
			`
object app extends ScalaModule {
  def bomMvnDeps = Seq(mvn"a:bom:1")
}
object other extends ScalaModule {
  println(mvn"a:loose:1")
}`,
			[]millDep{{"a:loose", "1", core.Runtime}},
		},
		"a def ends with its own braces": {
			`
def bomMvnDeps = Task { Seq(mvn"a:bom:1") }
println(mvn"a:loose:1")`,
			[]millDep{{"a:loose", "1", core.Runtime}},
		},
		"a def ends where the next object starts": {
			`
def bomMvnDeps = Seq(mvn"a:bom:1")
object other extends ScalaModule {
  println(mvn"a:loose:1")
}`,
			[]millDep{{"a:loose", "1", core.Runtime}},
		},
		"only the exact bom def names are filtered": {
			`def kabomDeps = Seq(mvn"a:kabom:1")`,
			[]millDep{{"a:kabom", "1", core.Runtime}},
		},
		"a reassigned var is not a constant": {
			"var v = \"1\"\nv = \"2\"\ndef mvnDeps = Seq(mvn\"a:lib:$v\")",
			[]millDep{{"a:lib", "", core.Runtime}},
		},
		"an inner val that is not a plain string shadows the outer one": {
			"val v = \"1\"\nobject app extends ScalaModule {\n  val v = sys.props(\"version\")\n  def mvnDeps = Seq(mvn\"a:lib:$v\")\n}",
			[]millDep{{"a:lib", "", core.Runtime}},
		},
		"an inner def that is a call shadows the outer val": {
			"val v = \"1\"\nobject app extends ScalaModule {\n  def v = computed()\n  def mvnDeps = Seq(mvn\"a:lib:$v\")\n}",
			[]millDep{{"a:lib", "", core.Runtime}},
		},
		"a character literal brace inside an interpolation": {
			"val note = s\"${List('{')}\"\ndef mvnDeps = Seq(mvn\"a:real:1\")",
			[]millDep{{"a:real", "1", core.Runtime}},
		},
		"block comments nest": {
			"/* outer\n  /* inner */\n  def mvnDeps = Seq(mvn\"a:fake:1\")\n*/\ndef mvnDeps = Seq(mvn\"a:real:1\")",
			[]millDep{{"a:real", "1", core.Runtime}},
		},
		"a block comment after a val does not hide the rest of its expression": {
			"val v = \"1\" /* release prefix */ + \".2\"\ndef mvnDeps = Seq(mvn\"a:lib:$v\")",
			[]millDep{{"a:lib", "", core.Runtime}},
		},
		"a block comment after a plain val is skipped": {
			"val v = \"1\" /* pinned */\ndef mvnDeps = Seq(mvn\"a:lib:$v\")",
			[]millDep{{"a:lib", "1", core.Runtime}},
		},
		"a plain val still resolves next to a def of another name": {
			"val v = \"1\"\ndef w = computed()\ndef mvnDeps = Seq(mvn\"a:lib:$v\")",
			[]millDep{{"a:lib", "1", core.Runtime}},
		},
		"no dependencies": {
			`object x extends ScalaModule { def scalaVersion = "3.3.1" }`,
			nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := parseMill(t, "build.mill", tc.content); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("dependencies =\n%v\nwant\n%v", got, tc.want)
			}
		})
	}
}

func TestMillRegistration(t *testing.T) {
	for _, name := range []string{"build.mill", "build.sc", "sub/build.sc"} {
		parser, ecosystem, kind := core.IdentifyParser(name)
		if _, ok := parser.(*millParser); !ok || ecosystem != "maven" || kind != core.Manifest {
			t.Errorf("IdentifyParser(%q) = %T %q %q, want the Mill parser for maven", name, parser, ecosystem, kind)
		}
	}
}

func TestMillResolutionIsLinearInReferences(t *testing.T) {
	var b strings.Builder
	const n = 20000
	for i := 0; i < n; i++ {
		b.WriteString("val v = \"1\"\n")
	}
	b.WriteString("def mvnDeps = Seq(\n")
	for i := 0; i < n; i++ {
		b.WriteString("  mvn\"a:lib:$v\",\n")
	}
	b.WriteString(")\n")
	start := time.Now()
	got := parseMill(t, "build.mill", b.String())
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Errorf("parsing %d vals and %d references took %v, want linear time", n, n, elapsed)
	}
	if want := []millDep{{"a:lib", "1", core.Runtime}}; !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %v, want %v", got, want)
	}
}
