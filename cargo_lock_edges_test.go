package manifests

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const cratesIO = "https://github.com/rust-lang/crates.io-index"

func lockEdgesOf(t *testing.T, lock string) *ParseResult {
	t.Helper()
	res, err := Parse("Cargo.lock", []byte(lock))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func hasEdge(res *ParseResult, from, to DependencyRef) bool {
	return slices.Contains(res.Edges, Edge{From: from, To: to})
}

func TestCargoLockEdgesFixture(t *testing.T) {
	content, err := os.ReadFile("testdata/cargo/Cargo.lock")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Parse("Cargo.lock", content)
	if err != nil {
		t.Fatal(err)
	}

	rand := DependencyRef{Name: "rand", Version: "0.4.6", RegistryURL: cratesIO}
	core03 := DependencyRef{Name: "rand_core", Version: "0.3.1", RegistryURL: cratesIO}
	core04 := DependencyRef{Name: "rand_core", Version: "0.4.2", RegistryURL: cratesIO}
	aho := DependencyRef{Name: "aho-corasick", Version: "0.7.18", RegistryURL: cratesIO}
	memchr := DependencyRef{Name: "memchr", Version: "2.5.0", RegistryURL: cratesIO}

	if !hasEdge(res, rand, core03) {
		t.Errorf("missing rand 0.4.6 -> rand_core 0.3.1 in %+v", res.Edges)
	}
	if !hasEdge(res, core03, core04) {
		t.Errorf("missing rand_core 0.3.1 -> rand_core 0.4.2")
	}
	if hasEdge(res, rand, core04) {
		t.Errorf("rand must not depend directly on rand_core 0.4.2")
	}
	if !hasEdge(res, aho, memchr) {
		t.Errorf("missing aho-corasick -> memchr 2.5.0 in %+v", res.Edges)
	}
}

func TestCargoLockEdgeResolution(t *testing.T) {
	header := "version = 3\n\n"
	pkg := func(name, version, source string, deps ...string) string {
		var b strings.Builder
		b.WriteString("[[package]]\nname = \"" + name + "\"\nversion = \"" + version + "\"\n")
		if source != "" {
			b.WriteString("source = \"" + source + "\"\n")
		}
		if len(deps) > 0 {
			b.WriteString("dependencies = [\n")
			for _, d := range deps {
				b.WriteString(" \"" + d + "\",\n")
			}
			b.WriteString("]\n")
		}
		return b.String() + "\n"
	}
	reg := "registry+" + cratesIO
	other := "registry+https://example.com/index"

	t.Run("forward reference", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "b")+pkg("b", "2.0.0", reg))
		a := DependencyRef{Name: "a", Version: "1.0.0", RegistryURL: cratesIO}
		b := DependencyRef{Name: "b", Version: "2.0.0", RegistryURL: cratesIO}
		if !hasEdge(res, a, b) || len(res.Edges) != 1 {
			t.Errorf("Edges = %+v, want one a -> b edge", res.Edges)
		}
	})

	t.Run("version form picks one of two versions", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "b 2.0.0")+pkg("b", "1.0.0", reg)+pkg("b", "2.0.0", reg))
		if len(res.Edges) != 1 || res.Edges[0].To.Version != "2.0.0" {
			t.Errorf("Edges = %+v, want a -> b 2.0.0", res.Edges)
		}
	})

	t.Run("source form picks one of two sources", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "b 1.0.0 ("+other+")")+pkg("b", "1.0.0", reg)+pkg("b", "1.0.0", other))
		if len(res.Edges) != 1 || res.Edges[0].To.RegistryURL != "https://example.com/index" {
			t.Errorf("Edges = %+v, want a -> b from the other registry", res.Edges)
		}
	})

	t.Run("ambiguous bare name is left out and reported", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "b")+pkg("b", "1.0.0", reg)+pkg("b", "2.0.0", reg))
		if len(res.Edges) != 0 {
			t.Errorf("Edges = %+v, want none", res.Edges)
		}
		if len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "more than one") {
			t.Errorf("Diagnostics = %+v, want one ambiguity report", res.Diagnostics)
		}
	})

	t.Run("missing target is left out and reported", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "gone"))
		if len(res.Edges) != 0 || len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "no package") {
			t.Errorf("Edges = %+v, Diagnostics = %+v", res.Edges, res.Diagnostics)
		}
	})

	t.Run("workspace package keeps its edges without being a dependency", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("app", "0.1.0", "", "b")+pkg("b", "1.0.0", reg))
		app := DependencyRef{Name: "app", Version: "0.1.0"}
		b := DependencyRef{Name: "b", Version: "1.0.0", RegistryURL: cratesIO}
		if !hasEdge(res, app, b) {
			t.Errorf("Edges = %+v, want app -> b", res.Edges)
		}
		for _, dep := range res.Dependencies {
			if dep.Name == "app" {
				t.Errorf("workspace package app listed as a dependency")
			}
		}
	})

	t.Run("inline empty list", func(t *testing.T) {
		res := lockEdgesOf(t, header+"[[package]]\nname = \"a\"\nversion = \"1.0.0\"\nsource = \""+reg+"\"\ndependencies = []\n\n"+pkg("b", "1.0.0", reg))
		if len(res.Edges) != 0 || len(res.Dependencies) != 2 {
			t.Errorf("Edges = %+v, Dependencies = %+v", res.Edges, res.Dependencies)
		}
	})

	t.Run("tables after the packages are not packages", func(t *testing.T) {
		res := lockEdgesOf(t, header+pkg("a", "1.0.0", reg, "b")+pkg("b", "1.0.0", reg)+
			"[[patch.unused]]\nname = \"b\"\nversion = \"9.9.9\"\nsource = \""+reg+"\"\n\n[metadata]\n")
		if len(res.Edges) != 1 || res.Edges[0].To.Version != "1.0.0" {
			t.Errorf("Edges = %+v, want a -> b 1.0.0", res.Edges)
		}
		for _, dep := range res.Dependencies {
			if dep.Name == "b" && dep.Version != "1.0.0" {
				t.Errorf("patch table overwrote b: %+v", dep)
			}
		}
	})

	t.Run("git source ends at the ref while the package source adds the commit", func(t *testing.T) {
		git := "git+https://github.com/nix-rust/nix?tag=v0.29.0"
		sha := "1dad4d8d04a2cd187fae87cb91c4f4e95ff0decd"
		res := lockEdgesOf(t, header+
			pkg("git_consumer", "0.1.0", "", "nix 0.29.0 ("+git+")")+
			pkg("nix", "0.29.0", reg)+
			pkg("nix", "0.29.0", git+"#"+sha))
		if len(res.Diagnostics) != 0 {
			t.Errorf("Diagnostics = %+v, want none", res.Diagnostics)
		}
		consumer := DependencyRef{Name: "git_consumer", Version: "0.1.0"}
		nix := DependencyRef{Name: "nix", Version: "0.29.0", RegistryURL: git + "#" + sha}
		if !hasEdge(res, consumer, nix) || len(res.Edges) != 1 {
			t.Errorf("Edges = %+v, want one git_consumer -> the git nix edge", res.Edges)
		}
	})

	t.Run("v1 lockfile root package keeps its edges", func(t *testing.T) {
		res := lockEdgesOf(t, "[root]\nname = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n \"b 1.0.0 (registry+"+cratesIO+")\",\n]\n\n"+
			"[[package]]\nname = \"b\"\nversion = \"1.0.0\"\nsource = \""+reg+"\"\n")
		app := DependencyRef{Name: "app", Version: "0.1.0"}
		b := DependencyRef{Name: "b", Version: "1.0.0", RegistryURL: cratesIO}
		if !hasEdge(res, app, b) || len(res.Diagnostics) != 0 {
			t.Errorf("Edges = %+v, Diagnostics = %+v, want app -> b", res.Edges, res.Diagnostics)
		}
		for _, dep := range res.Dependencies {
			if dep.Name == "app" {
				t.Errorf("root package app listed as a dependency")
			}
		}
	})

	t.Run("one-line dependencies list", func(t *testing.T) {
		res := lockEdgesOf(t, header+"[[package]]\nname = \"a\"\nversion = \"1.0.0\"\nsource = \""+reg+"\"\ndependencies = [\"b\", \"c 2.0.0 ("+reg+")\"]\n\n"+
			pkg("b", "1.0.0", reg)+pkg("c", "2.0.0", reg))
		a := DependencyRef{Name: "a", Version: "1.0.0", RegistryURL: cratesIO}
		b := DependencyRef{Name: "b", Version: "1.0.0", RegistryURL: cratesIO}
		c := DependencyRef{Name: "c", Version: "2.0.0", RegistryURL: cratesIO}
		if !hasEdge(res, a, b) || !hasEdge(res, a, c) || len(res.Edges) != 2 {
			t.Errorf("Edges = %+v, want a -> b and a -> c", res.Edges)
		}
	})

	t.Run("a Cargo.toml has no edges", func(t *testing.T) {
		res, err := Parse("Cargo.toml", []byte("[package]\nname = \"x\"\nversion = \"1.0.0\"\n[dependencies]\nserde = \"1\"\n"))
		if err != nil || len(res.Edges) != 0 {
			t.Errorf("Edges = %+v, err = %v", res.Edges, err)
		}
	})
}
