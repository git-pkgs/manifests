package manifests

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTerraformConfigIdentify(t *testing.T) {
	for _, path := range []string{"main.tf", "modules/vpc/versions.tf", "main.tofu", "envs/prod/providers.tofu"} {
		if eco, kind, ok := Identify(path); !ok || eco != "terraform" || kind != Manifest {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	for _, path := range []string{"main.tf.json", "terraform.tfvars", "main.tftpl"} {
		if eco, _, ok := Identify(path); ok && eco == "terraform" {
			t.Errorf("%s should not be identified as terraform", path)
		}
	}
}

func TestTerraformConfigParse(t *testing.T) {
	type want struct {
		location, name, version, purl, registry string
		source                                  Source
	}
	tests := []struct {
		path string
		want []want
	}{
		{"testdata/terraform/main.tf", []want{
			{"terraform/required_providers/aws", "hashicorp/aws", ">= 5.0, < 7.0", "pkg:terraform/hashicorp/aws", "", Source{}},
			{"terraform/required_providers/azapi", "azure/azapi", "~> 2.0", "pkg:terraform/azure/azapi", "", Source{}},
			{"terraform/required_providers/random", "hashicorp/random", "~> 3.6", "pkg:terraform/hashicorp/random", "", Source{}},
			{"terraform/required_providers/tls", "hashicorp/tls", ">= 4.0", "pkg:terraform/hashicorp/tls", "", Source{}},
			{"terraform/required_providers/internal", "acme/internal", "", "pkg:terraform/acme/internal?repository_url=https:%2F%2Ftf.example.com", "https://tf.example.com", Source{}},
			{"module/vpc", "terraform-aws-modules/vpc/aws", "~> 5.8", "pkg:terraform/terraform-aws-modules/vpc/aws", "", Source{}},
			{"module/consul_cluster", "hashicorp/consul/aws", "0.11.0", "pkg:terraform/hashicorp/consul/aws", "", Source{}},
			{"module/private", "example-corp/k8s-cluster/azurerm", "1.1.0", "pkg:terraform/example-corp/k8s-cluster/azurerm?repository_url=https:%2F%2Fapp.terraform.io", "https://app.terraform.io", Source{}},
			{"module/network", "network", "", "", "", Source{Kind: SourceGit, Value: "https://example.com/infra/network.git", Ref: "v1.2.0", Rel: "modules/vpc"}},
			{"module/ssh_key", "ssh_key", "", "", "", Source{Kind: SourceGit, Value: "ssh://git@example.com/infra/storage.git", Ref: "main"}},
			{"module/scp", "scp", "", "", "", Source{Kind: SourceGit, Value: "ssh://git@github.com/example/scp-module.git", Ref: "51d462976d84fdea54b47d80dcabbf680badcdb8"}},
			{"module/github", "github", "", "", "", Source{Kind: SourceGit, Value: "https://github.com/example/terraform-modules.git", Ref: "v0.1.0", Rel: "consul"}},
			{"module/bitbucket", "bitbucket", "", "", "", Source{Kind: SourceGit, Value: "https://bitbucket.org/example/terraform-module.git"}},
			{"module/local", "local", "", "", "", Source{Kind: SourcePath, Value: "./modules/app"}},
			{"module/archive", "archive", "", "", "", Source{Kind: SourceURL, Value: "https://example.com/vpc-module.zip"}},
			{"module/s3", "s3", "", "", "", Source{Kind: SourceURL, Value: "s3::https://s3-eu-west-1.amazonaws.com/examplecorp-terraform-modules/vpc.zip"}},
		}},
		{"testdata/terraform/versions.tofu", []want{
			{"terraform/required_providers/google", "hashicorp/google", ">= 6.0", "pkg:terraform/hashicorp/google?repository_url=https:%2F%2Fregistry.opentofu.org", "https://registry.opentofu.org", Source{}},
			{"module/bucket", "terraform-google-modules/cloud-storage/google", "~> 9.0", "pkg:terraform/terraform-google-modules/cloud-storage/google?repository_url=https:%2F%2Fregistry.opentofu.org", "https://registry.opentofu.org", Source{}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			content, err := os.ReadFile(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(tt.path, content)
			if err != nil {
				t.Fatal(err)
			}
			if got.Ecosystem != "terraform" || got.Kind != Manifest || len(got.Declarations) != len(tt.want) || len(got.Dependencies) != len(tt.want) {
				t.Fatalf("got %s %s with %d dependencies and %d declarations, want %d", got.Ecosystem, got.Kind, len(got.Dependencies), len(got.Declarations), len(tt.want))
			}
			for i, w := range tt.want {
				decl, dep := got.Declarations[i], got.Dependencies[i]
				if decl.Location != w.location || decl.Name != w.name || decl.Version != w.version || decl.PURL != w.purl ||
					decl.Source != w.source || decl.Scope != Runtime || !decl.Direct {
					t.Errorf("declaration %d = %+v, want %+v", i, decl, w)
				}
				if dep.Name != w.name || dep.Version != w.version || dep.PURL != w.purl || dep.RegistryURL != w.registry ||
					dep.Source != w.source || dep.Scope != Runtime || !dep.Direct {
					t.Errorf("dependency %d = %+v, want %+v", i, dep, w)
				}
			}
			if b, _ := json.Marshal(got); strings.Contains(string(b), "s3cret") || strings.Contains(string(b), "c2VjcmV0") {
				t.Errorf("credentials leaked into the result: %s", b)
			}
		})
	}
}
