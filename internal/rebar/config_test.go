package rebar

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestRebarConfig(t *testing.T) {
	content, err := os.ReadFile("../../testdata/rebar/rebar.config")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&rebarConfigParser{}).Parse("rebar.config", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	runtime := func(name, version string, source core.Source) core.Dependency {
		return core.Dependency{Name: name, Version: version, Scope: core.Runtime, Direct: true, Source: source}
	}
	git := func(url string) core.Source { return core.Source{Kind: core.SourceGit, Value: url} }
	recon := git("https://github.com/ferd/recon.git")
	recon.Tag = "2.5.3"
	hackney := git("https://github.com/benoitc/hackney.git")
	hackney.Branch = "master"
	meck := git("git://github.com/eproxus/meck.git")
	meck.Ref = "a1b2c3d"
	rebarMix := git("https://github.com/tsloughter/rebar3_tools.git")
	rebarMix.Branch, rebarMix.Rel = "main", "rebar_mix"
	legacy := git("https://github.com/example/legacy.git")
	legacy.Ref = "HEAD"

	want := []core.Dependency{
		runtime("jsx", "", core.Source{}),
		runtime("cowboy", "2.10.0", core.Source{}),
		runtime("lager", "~> 3.9", core.Source{}),
		runtime("jiffy_fork", "1.1.1", core.Source{}),
		runtime("gproc_ng", "", core.Source{}),
		runtime("recon", "", recon),
		runtime("hackney", "", hackney),
		runtime("meck", "", meck),
		runtime("rebar_mix", "", rebarMix),
		runtime("legacy", "", legacy),
		runtime("hgdep", "", core.Source{Kind: core.SourceURL, Value: "https://hg.example.com/hgdep", Tag: "1.0"}),
		{Name: "rebar3_format", Scope: core.Build, Direct: true},
		{Name: "rebar3_hex", Version: "7.0.7", Scope: core.Build, Direct: true},
		{Name: "rebar3_proper", Version: "0.12.1", Scope: core.Build, Direct: true},
		{Name: "proper", Version: "1.4.0", Scope: core.Test, Direct: true},
		{Name: "meck", Scope: core.Test, Direct: true},
		{Name: "covertool", Scope: core.Build, Direct: true},
		{Name: "edown", Version: "0.8.4", Scope: core.Development, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}

	wantLocations := map[int]string{
		0:  "deps/jsx",
		3:  "deps/jiffy",
		4:  "deps/gproc",
		11: "project_plugins/rebar3_format",
		13: "plugins/rebar3_proper",
		15: "profiles/test/deps/meck",
		16: "profiles/test/plugins/covertool",
		17: "profiles/docs/deps/edown",
	}
	if len(res.Declarations) != len(want) {
		t.Fatalf("declarations = %+v", res.Declarations)
	}
	for index, location := range wantLocations {
		if got := res.Declarations[index].Location; got != location {
			t.Errorf("declaration %d location = %q, want %q", index, got, location)
		}
	}
}

func TestRebarConfigSkipsMalformedEntries(t *testing.T) {
	content := `{deps, [ok, "string", {}, {"name", "1.0"}, {bad, {pkg}}, {bad, {git, url}}, {bad, {unknown}}]}.
{deps, not_a_list}.
{profiles, [{test, not_a_list}, bare, {test, [{profiles, [{nested, [{deps, [nested]}]}]}]}]}.`
	res, err := (&rebarConfigParser{}).Parse("rebar.config", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Dependency{{Name: "ok", Scope: core.Runtime, Direct: true}}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
}

func TestRebarConfigInvalid(t *testing.T) {
	for _, content := range []string{"{deps, [jsx]}", strings.Repeat("[", 1_000_000)} {
		if _, err := (&rebarConfigParser{}).Parse("rebar.config", []byte(content)); err == nil {
			t.Errorf("expected a parse error for %.20q", content)
		}
	}
}
