package manifests

import (
	"os"
	"reflect"
	"testing"
)

func TestSbtLockIdentifyAndParse(t *testing.T) {
	for _, path := range []string{"build.sbt.lock", "modules/core/build.sbt.lock"} {
		if eco, kind, ok := Identify(path); !ok || eco != "maven" || kind != Lockfile {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}

	content, err := os.ReadFile("testdata/maven/sbt-lock/build.sbt.lock")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse("build.sbt.lock", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "maven" || got.Kind != Lockfile || len(got.Dependencies) != 3 {
		t.Fatalf("got %s %s with %d dependencies", got.Ecosystem, got.Kind, len(got.Dependencies))
	}
	want := []struct {
		purl      string
		scope     Scope
		integrity string
		artifacts []ArtifactIntegrity
	}{
		{"pkg:maven/javax.servlet/javax.servlet-api@4.0.1", Optional, "sha1-a27082684a2ff0bf397666c3943496c44541d1ca",
			[]ArtifactIntegrity{{Artifact: "javax.servlet-api.jar", Algorithm: "sha1", Digest: "a27082684a2ff0bf397666c3943496c44541d1ca"}}},
		{"pkg:maven/org.scala-lang/scala-library@2.13.18", Runtime, "sha1-eb2086988c25b08705472cc750654570900362e5",
			[]ArtifactIntegrity{{Artifact: "scala-library.jar", Algorithm: "sha1", Digest: "eb2086988c25b08705472cc750654570900362e5"}}},
		{"pkg:maven/org.scalatest/scalatest-core_2.13@3.2.19", Test, "sha1-1111111111111111111111111111111111111111",
			[]ArtifactIntegrity{
				{Artifact: "scalatest-core_2.13-test-jar.jar", Algorithm: "sha1", Digest: "2222222222222222222222222222222222222222"},
				{Artifact: "scalatest-core_2.13.jar", Algorithm: "sha1", Digest: "1111111111111111111111111111111111111111"},
			}},
	}
	for i, w := range want {
		dep := got.Dependencies[i]
		if dep.PURL != w.purl || dep.Scope != w.scope || dep.Integrity != w.integrity || dep.DirectKnown {
			t.Errorf("dependency %d = %s %s %s direct known %v, want %s %s %s", i, dep.PURL, dep.Scope, dep.Integrity, dep.DirectKnown, w.purl, w.scope, w.integrity)
		}
		if !reflect.DeepEqual(dep.Artifacts, w.artifacts) {
			t.Errorf("dependency %d artifacts = %+v, want %+v", i, dep.Artifacts, w.artifacts)
		}
	}
}
