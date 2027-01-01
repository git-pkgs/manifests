package terraform

import (
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestModuleRegistryAddress(t *testing.T) {
	for source, want := range map[string][2]string{
		"hashicorp/consul/aws":                      {"", "hashicorp/consul/aws"},
		"hashicorp/consul/aws//modules/x":           {"", "hashicorp/consul/aws"},
		"App.Terraform.io/corp/k8s/azurerm":         {"app.terraform.io", "corp/k8s/azurerm"},
		"tf.example.com:8443/corp/k8s/azurerm":      {"tf.example.com:8443", "corp/k8s/azurerm"},
		"github.com/hashicorp/example":              {},
		"github.com/corp/k8s/azurerm":               {},
		"bitbucket.org/corp/k8s/azurerm":            {},
		"localhost/corp/k8s/azurerm":                {},
		"xn--bcher-kva.example/corp/k8s/azurerm":    {},
		"user:s3cret@tf.example.com/corp/k8s/aws":   {},
		"hashicorp/consul/AWS":                      {},
		"hashicorp/-consul/aws":                     {},
		"hashicorp/consul/aws?ref=v1":               {},
		"hashicorp/consul/aws//sub?ref=v1":          {},
		"hashicorp/consul":                          {},
		"a/b/c/d/e":                                 {},
		"s3-eu-west-1.amazonaws.com/bucket/vpc.zip": {},
	} {
		host, name, ok := moduleRegistryAddress(source)
		if ok != (want[1] != "") || host != want[0] || name != want[1] {
			t.Errorf("moduleRegistryAddress(%q) = %q, %q, %v, want %q", source, host, name, ok, want)
		}
	}
}

func TestRemoteModuleSource(t *testing.T) {
	for source, want := range map[string]core.Source{
		"git::https://example.com/a.git":                      {Kind: core.SourceGit, Value: "https://example.com/a.git"},
		"git::https://u:p@example.com/a.git?ref=v1&depth=1":   {Kind: core.SourceGit, Value: "https://example.com/a.git", Ref: "v1"},
		"git::ssh://git@example.com/a.git//sub?sshkey=abc":    {Kind: core.SourceGit, Value: "ssh://git@example.com/a.git", Rel: "sub"},
		"git@example.com:org/a.git":                           {Kind: core.SourceGit, Value: "ssh://git@example.com/org/a.git"},
		"git::git@example.com:org/a.git":                      {Kind: core.SourceGit, Value: "ssh://git@example.com/org/a.git"},
		"github.com/org/repo/sub/dir//more?ref=x":             {Kind: core.SourceGit, Value: "https://github.com/org/repo.git", Ref: "x", Rel: "sub/dir/more"},
		"github.com/org/repo.git":                             {Kind: core.SourceGit, Value: "https://github.com/org/repo.git"},
		"hg::http://example.com/vpc.hg?ref=default":           {Kind: core.SourceURL, Value: "hg::http://example.com/vpc.hg"},
		"gcs::https://www.googleapis.com/storage/v1/b/m":      {Kind: core.SourceURL, Value: "gcs::https://www.googleapis.com/storage/v1/b/m"},
		"https://u:p@example.com/m.zip?archive=zip":           {Kind: core.SourceURL, Value: "https://example.com/m.zip"},
		"https://example.com/mod.zip?token=abc//MARKER":       {Kind: core.SourceURL, Value: "https://example.com/mod.zip"},
		"git::https://example.com/a.git?sshkey=abc//X&ref=v1": {Kind: core.SourceGit, Value: "https://example.com/a.git", Ref: "v1"},
		"git::github.com/org/repo?ref=v1":                     {Kind: core.SourceGit, Value: "https://github.com/org/repo.git", Ref: "v1"},
		"git::bitbucket.org/org/repo":                         {Kind: core.SourceGit, Value: "https://bitbucket.org/org/repo.git"},
		"git://example.com/repo.git//sub?ref=v1":              {Kind: core.SourceGit, Value: "git://example.com/repo.git", Ref: "v1", Rel: "sub"},
		"hg::github.com/org/repo":                             {},
		"github.com/org":                                      {},
		"example.com/module.zip":                              {},
		"/abs/path/module":                                    {},
		"::https://example.com/m.zip":                         {},
		"a/b::https://example.com/m.zip":                      {},
	} {
		got, ok := remoteModuleSource(source)
		if ok != (want.Kind != "") || got != want {
			t.Errorf("remoteModuleSource(%q) = %+v, %v, want %+v", source, got, ok, want)
		}
	}
}

func TestProviderSource(t *testing.T) {
	for source, want := range map[string][2]string{
		"hashicorp/aws":                       {"", "hashicorp/aws"},
		"HashiCorp/AWS":                       {"", "hashicorp/aws"},
		"registry.opentofu.org/hashicorp/aws": {"registry.opentofu.org", "hashicorp/aws"},
		"tf.example.com:8443/acme/internal":   {"tf.example.com:8443", "acme/internal"},
		"terraform.io/builtin/terraform":      {},
		"-/aws":                               {},
		"aws":                                 {"", "hashicorp/aws"},
		"a/b/c/d":                             {},
		"user@tf.example.com/acme/internal":   {},
		"hashicorp/aws_x":                     {},
		"hashicorp/google-beta":               {"", "hashicorp/google-beta"},
		"xn--bcher-kva.example/acme/x":        {"xn--bcher-kva.example", "acme/x"},
		"hashicorp/aws-":                      {},
		"hashicorp/-aws":                      {},
		"-hashicorp/aws":                      {},
		"hashicorp/goo--gle":                  {},
		"example.com/hashicorp/badtype-":      {},
		"":                                    {},
	} {
		host, name, ok := providerSource(source)
		if ok != (want[1] != "") || host != want[0] || name != want[1] {
			t.Errorf("providerSource(%q) = %q, %q, %v, want %q", source, host, name, ok, want)
		}
	}
}

func TestConfigParseSkipsAndDeduplicates(t *testing.T) {
	res, err := (&configParser{}).Parse("main.tf", []byte(`
module "explicit" {
  source  = "registry.terraform.io/corp/net/aws"
  version = "3.0.0"
}
module "a" {
  source  = "corp/net/aws"
  version = "1.0.0"
}
module "b" {
  source  = "corp/net/aws"
  version = "2.0.0"
}
module "c" { source = "${var.s}" }
module "d" {}
module "e" "extra" { source = "corp/x/aws" }
module {
  source = "corp/y/aws"
}
resource "null_resource" "x" {
  module "nested" { source = "corp/z/aws" }
}
terraform {
  required_providers {
    aws = { source = var.s }
    Bad = "1.0"
    under_score = "1.0"
    tf = 1
    dup = "1.0"
  }
  required_providers {
    dup = "2.0"
  }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range res.Declarations {
		got = append(got, d.Location+" "+d.Name+"@"+d.Version)
	}
	want := []string{"module/explicit corp/net/aws@3.0.0", "module/a corp/net/aws@1.0.0", "module/b corp/net/aws@2.0.0",
		"terraform/required_providers/dup hashicorp/dup@1.0", "terraform/required_providers/dup/2 hashicorp/dup@2.0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("declarations = %q, want %q", got, want)
	}
	// The explicit default registry comes first, so it builds the dependency.
	if len(res.Dependencies) != 2 || res.Dependencies[0].Version != "3.0.0" || res.Dependencies[1].Version != "1.0" {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
	for _, dep := range res.Dependencies {
		if dep.RegistryURL != "" || dep.PURL != "pkg:terraform/"+dep.Name {
			t.Errorf("dependency %s has RegistryURL %q and PURL %q, want the default registry", dep.Name, dep.RegistryURL, dep.PURL)
		}
	}

	for _, content := range []string{"", "# only comments\n", "variable \"x\" {}\n"} {
		res, err := (&configParser{}).Parse("main.tf", []byte(content))
		if err != nil || res.Dependencies != nil || res.Declarations != nil {
			t.Errorf("Parse(%q) = %+v, %v", content, res, err)
		}
	}
}

func TestProviderEntryRules(t *testing.T) {
	res, err := (&configParser{}).Parse("main.tf", []byte(`
terraform {
  required_providers {
    aws- = "1.0"
    -aws = "1.0"
    goo--gle = "1.0"
    google-beta = "~> 6.0"
    terraform = {}
    bare = { source = "aws", version = ">= 5.0" }
    legacy_tf = { source = "hashicorp/terraform" }
  }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range res.Declarations {
		got = append(got, d.Location+" "+d.Name+"@"+d.Version)
	}
	// terraform without a source is the built-in provider, while an explicit hashicorp/terraform is kept.
	want := []string{
		"terraform/required_providers/google-beta hashicorp/google-beta@~> 6.0",
		"terraform/required_providers/bare hashicorp/aws@>= 5.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("declarations = %q, want %q", got, want)
	}

	res, err = (&configParser{}).Parse("main.tf", []byte(`
terraform {
  required_providers {
    terraform = "~> 1.0"
    tf = { source = "hashicorp/terraform" }
  }
}
`))
	if err != nil || len(res.Declarations) != 1 || res.Declarations[0].Location != "terraform/required_providers/tf" {
		t.Errorf("declarations = %+v, %v", res.Declarations, err)
	}
}

func TestConfigParseHeredocInInterpolation(t *testing.T) {
	res, err := (&configParser{}).Parse("main.tf", []byte(`locals {
  x = "${<<EOT
one " quote and a } brace
EOT
}"
}
module "ok" { source = "corp/net/aws" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dependencies) != 1 || res.Dependencies[0].Name != "corp/net/aws" {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
	if _, err := parseHCL([]byte("x = \"${<<EOT\nno end\n}\"\n"), true); err == nil {
		t.Error("expected an error for an unterminated heredoc inside a template")
	}
}

func TestParseHCLTemplates(t *testing.T) {
	body, err := parseHCL([]byte(`a = "x-${var.y}-${"nested ${q}"}"
b = <<EOT
  text with "quotes" and ${interp}
EOT
c = <<-EOT
    indented
    EOT
d = { source = "s", version = "v", nested = { k = "x" }, list = ["a"], other = var.x }
e = { for k, v in var.m : k => v }
f = "$${literal}"
g = "%{ if true }yes%{ endif }"
h = "${join(",", /* " */ ["a"])}"
i = "${join(",", # "
  ["a"])}"
é = "unicode"
`), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c", "e", "g", "h", "i"} {
		if v := body.attrs[name]; v.literal {
			t.Errorf("%s = %+v, want non-literal", name, v)
		}
	}
	if f, _ := body.stringAttr("f"); f != "${literal}" {
		t.Errorf("f = %q", f)
	}
	d := body.attrs["d"]
	if s, _ := d.object["source"].asString(); s != "s" || !d.object["nested"].literal || d.object["other"].literal ||
		!reflect.DeepEqual(d.object["list"].list, []string{"a"}) {
		t.Errorf("d = %+v", d)
	}
	if s, _ := body.stringAttr("é"); s != "unicode" {
		t.Errorf("é = %q", s)
	}
	if !reflect.DeepEqual(body.order, []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "é"}) {
		t.Errorf("order = %q", body.order)
	}

	nested := func(levels int) []byte {
		return []byte("a = " + strings.Repeat(`"${`, levels) + `"ok"` + strings.Repeat(`}"`, levels) + "\n")
	}
	if _, err := parseHCL(nested(maxHCLDepth), true); err != nil {
		t.Errorf("%d nested templates: %v", maxHCLDepth, err)
	}
	if _, err := parseHCL(nested(1_000_000), true); err == nil {
		t.Error("expected an error for deeply nested templates")
	}

	for _, content := range []string{
		`a = "${var.x"`,
		`a = "${"unterminated}`,
		"a = <<EOT\nno end\n",
		"a = <<\nx\n",
		"a = <<EOT",
		"a = <<9X\n9X\n",
		"a = \"${ /* unterminated\"",
		"a = " + strings.Repeat(`"${`, maxHCLDepth+1) + `"ok"` + strings.Repeat(`}"`, maxHCLDepth+1),
	} {
		if _, err := parseHCL([]byte(content), true); err == nil {
			t.Errorf("expected an error for %q", content)
		}
	}
}
