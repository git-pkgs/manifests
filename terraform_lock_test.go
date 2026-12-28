package manifests

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestTerraformLockIdentifyAndParse(t *testing.T) {
	for _, path := range []string{".terraform.lock.hcl", "envs/prod/.terraform.lock.hcl"} {
		if eco, kind, ok := Identify(path); !ok || eco != "terraform" || kind != Lockfile {
			t.Errorf("Identify(%q) = %q, %q, %v", path, eco, kind, ok)
		}
	}
	if _, _, ok := Identify("terraform.lock.hcl"); ok {
		t.Error("terraform.lock.hcl without the leading dot should not be identified")
	}

	content, err := os.ReadFile("testdata/terraform/.terraform.lock.hcl")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(".terraform.lock.hcl", content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ecosystem != "terraform" || got.Kind != Lockfile || len(got.Dependencies) != 3 {
		t.Fatalf("got %s %s with %d dependencies: %+v", got.Ecosystem, got.Kind, len(got.Dependencies), got.Dependencies)
	}
	want := []struct {
		name, version, purl, registry string
		requests                      []DependencyRequest
		artifacts                     []ArtifactIntegrity
	}{
		{
			"hashicorp/aws", "6.31.0", "pkg:terraform/hashicorp/aws@6.31.0", "https://registry.terraform.io",
			[]DependencyRequest{{Name: "hashicorp/aws", Constraint: ">= 5.0.0, ~> 6.31", Scope: Runtime, Location: "provider/registry.terraform.io%2Fhashicorp%2Faws"}},
			[]ArtifactIntegrity{
				{Artifact: "package", Algorithm: "h1", Digest: "8ylMF1VIXmf5Dc2Ew5BGOx+T1jblHB0Ik6nzxWxuu2Y="},
				{Artifact: "zip", Algorithm: "zh", Digest: "0184b83f61dfb2f90f051d6a10e85d554809eb7dec13c49000bc884cfd1e956d"},
				{Artifact: "zip", Algorithm: "zh", Digest: "16f76019ad67f0dfafea2c65b17bd1aa289cb5c275521df71337e23b08af6fec"},
			},
		},
		{
			"hashicorp/random", "3.7.2", "pkg:terraform/hashicorp/random@3.7.2?repository_url=https:%2F%2Fregistry.opentofu.org", "https://registry.opentofu.org",
			nil,
			[]ArtifactIntegrity{
				{Artifact: "package", Algorithm: "h1", Digest: "0hcNr59VEJbhZYwuDE/ysmyTS0evkfcLarlni+zATPM="},
				{Artifact: "package", Algorithm: "h1", Digest: "KG4NuIBl1mRWU0KD/BGfCi1YN/j3F7H4YgeeM7iSdNs="},
			},
		},
		{
			"acme/internal", "0.4.1", "pkg:terraform/acme/internal@0.4.1?repository_url=https:%2F%2Ftf.example.com", "https://tf.example.com",
			nil, nil,
		},
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "s3cret") {
		t.Errorf("credentials from a provider host leaked into the result: %s", b)
	}
	for i, w := range want {
		dep := got.Dependencies[i]
		if dep.Name != w.name || dep.Version != w.version || dep.PURL != w.purl || dep.RegistryURL != w.registry ||
			dep.Scope != Runtime || dep.Integrity != "" || dep.DirectKnown {
			t.Errorf("dependency %d = %+v", i, dep)
		}
		if !reflect.DeepEqual(dep.Requests, w.requests) {
			t.Errorf("dependency %d requests = %+v, want %+v", i, dep.Requests, w.requests)
		}
		if !reflect.DeepEqual(dep.Artifacts, w.artifacts) {
			t.Errorf("dependency %d artifacts = %+v, want %+v", i, dep.Artifacts, w.artifacts)
		}
	}
}
