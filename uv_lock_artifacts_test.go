package manifests

import (
	"os"
	"reflect"
	"testing"
)

func TestUVLockArtifacts(t *testing.T) {
	// https://github.com/git-pkgs/manifests/issues/236
	content, err := os.ReadFile("testdata/pypi/uv.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	result, err := Parse("uv.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// One dependency per package entry, however many files it lists.
	if len(result.Dependencies) != 36 {
		t.Fatalf("got %d dependencies, want 36", len(result.Dependencies))
	}
	deps := make(map[string]Dependency)
	for _, dep := range result.Dependencies {
		deps[dep.Name] = dep
	}

	alabaster := deps["alabaster"]
	if want := "sha256-75a8b99c28a5dad50dd7f8ccdd447a121ddb3892da9e53d1ca5cca3106d58d65"; alabaster.Integrity != want {
		t.Errorf("alabaster Integrity = %q, want %q", alabaster.Integrity, want)
	}
	want := []ArtifactIntegrity{
		{Artifact: "alabaster-0.7.16-py3-none-any.whl", Algorithm: "sha256", Digest: "b46733c07dce03ae4e150330b975c75737fa60f0a7c591b6c8bf4928a28e2c92"},
		{Artifact: "alabaster-0.7.16.tar.gz", Algorithm: "sha256", Digest: "75a8b99c28a5dad50dd7f8ccdd447a121ddb3892da9e53d1ca5cca3106d58d65"},
	}
	if !reflect.DeepEqual(alabaster.Artifacts, want) {
		t.Errorf("alabaster Artifacts = %+v, want %+v", alabaster.Artifacts, want)
	}
}

func TestUVLockArtifactSources(t *testing.T) {
	const (
		header    = "version = 1\n\n[[package]]\nname = \"demo\"\nversion = \"1.0\"\n"
		pypi      = "source = { registry = \"https://pypi.org/simple\" }\n"
		linux     = "demo-1.0-cp312-cp312-manylinux_2_17_x86_64.whl"
		windows   = "demo-1.0-cp312-cp312-win_amd64.whl"
		pureWheel = "demo-1.0-py3-none-any.whl"
		archive   = "demo-1.0.tar.gz"
	)

	tests := []struct {
		name      string
		entry     string
		integrity string
		artifacts []ArtifactIntegrity
	}{
		{
			name: "two platform wheels without a source archive",
			entry: pypi + `wheels = [
    { url = "https://files.pythonhosted.org/packages/aa/` + windows + `", hash = "sha256:bbbb", size = 2 },
    { url = "https://files.pythonhosted.org/packages/bb/` + linux + `", hash = "sha256:aaaa", size = 1 },
]`,
			integrity: "sha256-bbbb",
			artifacts: []ArtifactIntegrity{
				{Artifact: linux, Algorithm: "sha256", Digest: "aaaa"},
				{Artifact: windows, Algorithm: "sha256", Digest: "bbbb"},
			},
		},
		{
			name: "local version escaped in the URL, with a fragment",
			entry: `source = { registry = "https://download.pytorch.org/whl/cpu" }
wheels = [{ url = "https://download.pytorch.org/whl/cpu/demo-1.0%2Bcpu-py3-none-any.whl#egg=a/b", hash = "sha256:aaaa" }]`,
			integrity: "sha256-aaaa",
			artifacts: []ArtifactIntegrity{{Artifact: "demo-1.0+cpu-py3-none-any.whl", Algorithm: "sha256", Digest: "aaaa"}},
		},
		{
			name: "local index",
			entry: `source = { registry = "../index" }
sdist = { path = "archives/` + archive + `", hash = "sha512:aaaa" }
wheels = [{ path = "` + pureWheel + `", hash = "sha256:bbbb" }]`,
			integrity: "sha512-aaaa",
			artifacts: []ArtifactIntegrity{
				{Artifact: pureWheel, Algorithm: "sha256", Digest: "bbbb"},
				{Artifact: archive, Algorithm: "sha512", Digest: "aaaa"},
			},
		},
		{
			name: "wheel given as a path",
			entry: `source = { path = "wheels/` + pureWheel + `" }
wheels = [{ filename = "` + pureWheel + `", hash = "sha256:aaaa" }]`,
			integrity: "sha256-aaaa",
			artifacts: []ArtifactIntegrity{{Artifact: pureWheel, Algorithm: "sha256", Digest: "aaaa"}},
		},
		{
			name: "source archive given as a URL",
			entry: `source = { url = "https://example.com/files/` + archive + `" }
sdist = { hash = "sha256:aaaa" }`,
			integrity: "sha256-aaaa",
			artifacts: []ArtifactIntegrity{{Artifact: archive, Algorithm: "sha256", Digest: "aaaa"}},
		},
		{
			name: "source archive given as a path",
			entry: `source = { path = "vendor/` + archive + `" }
sdist = { hash = "sha256:aaaa" }`,
			integrity: "sha256-aaaa",
			artifacts: []ArtifactIntegrity{{Artifact: archive, Algorithm: "sha256", Digest: "aaaa"}},
		},
		{
			name: "only distributions with a hash",
			entry: pypi + `sdist = { url = "https://files.pythonhosted.org/packages/aa/` + archive + `" }
wheels = [
    { url = "https://files.pythonhosted.org/packages/bb/` + linux + `" },
    { url = "https://files.pythonhosted.org/packages/cc/` + windows + `", hash = "sha256:bbbb" },
]`,
			integrity: "",
			artifacts: []ArtifactIntegrity{{Artifact: windows, Algorithm: "sha256", Digest: "bbbb"}},
		},
		{
			name:      "hash without an algorithm name",
			entry:     pypi + `sdist = { url = "https://files.pythonhosted.org/packages/aa/` + archive + `", hash = "aaaa" }`,
			integrity: "aaaa",
			artifacts: []ArtifactIntegrity{{Artifact: archive, Digest: "aaaa"}},
		},
		{
			name: "source URL without a file name",
			entry: `source = { url = "https://example.com" }
sdist = { hash = "sha256:aaaa" }`,
			integrity: "sha256-aaaa",
		},
		{
			name:  "no distributions",
			entry: `source = { editable = "." }`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Parse("uv.lock", []byte(header+tt.entry+"\n"))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if len(result.Dependencies) != 1 {
				t.Fatalf("got %d dependencies, want 1: %+v", len(result.Dependencies), result.Dependencies)
			}
			dep := result.Dependencies[0]
			if dep.Integrity != tt.integrity {
				t.Errorf("Integrity = %q, want %q", dep.Integrity, tt.integrity)
			}
			if !reflect.DeepEqual(dep.Artifacts, tt.artifacts) {
				t.Errorf("Artifacts = %+v, want %+v", dep.Artifacts, tt.artifacts)
			}
		})
	}
}
