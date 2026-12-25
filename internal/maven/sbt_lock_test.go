package maven

import (
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestSbtLockScope(t *testing.T) {
	tests := []struct {
		configurations []string
		want           core.Scope
	}{
		{[]string{"compile", "runtime", "test"}, core.Runtime},
		{[]string{"runtime"}, core.Runtime},
		{[]string{"provided", "test"}, core.Optional},
		{[]string{"optional"}, core.Optional},
		{[]string{"test"}, core.Test},
		{[]string{"scalafix"}, core.Runtime},
		{nil, core.Runtime},
	}
	for _, tt := range tests {
		if got := sbtLockScope(tt.configurations); got != tt.want {
			t.Errorf("sbtLockScope(%q) = %q, want %q", tt.configurations, got, tt.want)
		}
	}
}

func TestSbtLockParse(t *testing.T) {
	res, err := (&sbtLockParser{}).Parse("build.sbt.lock", []byte(`{"lockVersion": 1, "dependencies": [
  {"org": "org.example", "name": "a", "version": "1.0", "artifacts": [{"name": "a.jar", "hash": "nohash"}, {"name": "a-sources.jar", "hash": "sha1:"}], "configurations": ["compile"]},
  {"org": "org.example", "name": "a", "version": "1.0", "configurations": ["test"]},
  {"org": "", "name": "b", "version": "1.0"},
  {"org": "org.example", "name": "c", "version": ""}
]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dependencies) != 1 {
		t.Fatalf("got %+v", res.Dependencies)
	}
	if dep := res.Dependencies[0]; dep.Name != "org.example:a" || dep.Version != "1.0" || dep.Scope != core.Runtime || dep.Integrity != "" || dep.Artifacts != nil {
		t.Errorf("dependency = %+v", dep)
	}

	for _, content := range []string{`{"dependencies": []}`, `{"lockVersion": 2, "dependencies": []}`, `{"lockVersion": `} {
		if _, err := (&sbtLockParser{}).Parse("build.sbt.lock", []byte(content)); err == nil {
			t.Errorf("expected an error for %s", content)
		}
	}
}
