package terraform

import (
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestLockableProvider(t *testing.T) {
	tests := map[string][2]string{
		"registry.terraform.io/hashicorp/aws":       {"registry.terraform.io", "hashicorp/aws"},
		"registry.opentofu.org/integrations/github": {"registry.opentofu.org", "integrations/github"},
		"tf.example.com:8443/acme/my-provider":      {"tf.example.com:8443", "acme/my-provider"},
		"hashicorp/aws":                             {},
		"registry.terraform.io/hashicorp/aws/x":     {},
		"registry.terraform.io/HashiCorp/aws":       {},
		"Registry.Terraform.io/hashicorp/aws":       {},
		"registry.terraform.io/-/aws":               {},
		"terraform.io/builtin/terraform":            {},
		"registry.terraform.io//aws":                {},
		"bad host/hashicorp/aws":                    {},
		"user:s3cret@tf.example.com/acme/internal":  {},
		"tf.example.com?x=1/acme/internal":          {},
		"tf.example.com#frag/acme/internal":         {},
		"tf.example.com:notaport/acme/internal":     {},
		"..%2f/acme/internal":                       {},
		`tf.example.com\evil/acme/internal`:         {},
		"tf.example.com:0/acme/internal":            {},
		"tf.example.com:65536/acme/internal":        {},
		"tf.example.com:08443/acme/internal":        {},
		"tf.example.com:8443:1/acme/internal":       {},
		"-tf.example.com/acme/internal":             {},
		"tf..example.com/acme/internal":             {},
		"localhost:8080/acme/internal":              {"localhost:8080", "acme/internal"},
		"xn--bcher-kva.example/acme/internal":       {"xn--bcher-kva.example", "acme/internal"},
	}
	for addr, want := range tests {
		host, name, ok := lockableProvider(addr)
		if ok != (want[0] != "") || host != want[0] || name != want[1] {
			t.Errorf("lockableProvider(%q) = %q, %q, %v, want %q", addr, host, name, ok, want)
		}
	}
}

func TestLockHash(t *testing.T) {
	for hash, want := range map[string]core.ArtifactIntegrity{
		"h1:abc=": {Artifact: "package", Algorithm: "h1", Digest: "abc="},
		"zh:0123": {Artifact: "zip", Algorithm: "zh", Digest: "0123"},
		"h2:abc":  {},
		"h1:":     {},
		"abc":     {},
	} {
		got, ok := lockHash(hash)
		if ok != (want.Artifact != "") || got != want {
			t.Errorf("lockHash(%q) = %+v, %v", hash, got, ok)
		}
	}
}

func TestLockParseValues(t *testing.T) {
	res, err := (&lockParser{}).Parse(".terraform.lock.hcl", []byte(`
provider "registry.terraform.io/hashicorp/a" { version = "1.0.0" }
provider "registry.terraform.io/hashicorp/b" {
  version = var.version // not a literal
}
provider "registry.terraform.io/hashicorp/c" {
  version = "2.0.0"
  version = "9.9.9"
  constraints = ""
  hashes = ["h1:x=", 1]
}
provider "registry.terraform.io/hashicorp/d" {
  /* comment */ version = "3.0.0" # trailing
  hashes = ["zh:\u0061b", "zh:$${literal}"]
}
provider {
  version = "1.0.0"
}
provider "registry.terraform.io/hashicorp/e" "extra" {
  version = "1.0.0"
}
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, dep := range res.Dependencies {
		var hashes []string
		for _, artifact := range dep.Artifacts {
			hashes = append(hashes, artifact.Algorithm+":"+artifact.Digest)
		}
		got = append(got, dep.Name+"@"+dep.Version+" "+strings.Join(hashes, ",")+" "+strings.Repeat("r", len(dep.Requests)))
	}
	want := []string{"hashicorp/a@1.0.0  ", "hashicorp/c@2.0.0  ", "hashicorp/d@3.0.0 zh:ab,zh:${literal} "}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %q, want %q", got, want)
	}
}

func TestLockParseErrors(t *testing.T) {
	for _, content := range []string{
		`provider "registry.terraform.io/hashicorp/a" {`,
		`provider "registry.terraform.io/hashicorp/a" { version = "1.0.0`,
		`provider "registry.terraform.io/hashicorp/a" { version = "${var.v}" }`,
		"provider \"registry.terraform.io/hashicorp/a\" {\n  version = <<EOT\n1.0.0\nEOT\n}",
		`provider "registry.terraform.io/hashicorp/a" { version = "\q" }`,
		`provider "registry.terraform.io/hashicorp/a" { hashes = ["a", }`,
		`/* unterminated`,
		`}`,
		`= "x"`,
		strings.Repeat("a {", maxHCLDepth+2),
		"a = " + strings.Repeat("[", maxHCLDepth+2),
	} {
		if _, err := (&lockParser{}).Parse(".terraform.lock.hcl", []byte(content)); err == nil {
			t.Errorf("expected an error for %q", content)
		}
	}
	for _, content := range []string{"", "\ufeff# only a comment\n", "module \"x\" {}\n"} {
		res, err := (&lockParser{}).Parse(".terraform.lock.hcl", []byte(content))
		if err != nil || res.Dependencies != nil {
			t.Errorf("Parse(%q) = %+v, %v", content, res, err)
		}
	}
}
