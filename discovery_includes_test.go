package manifests

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// recordingReader records the files that discovery reads.
type recordingReader struct {
	*FSReader
	read []string
}

func (r *recordingReader) ReadFile(name string) ([]byte, error) {
	r.read = append(r.read, name)
	return r.FSReader.ReadFile(name)
}

func assertDiscovered(t *testing.T, got, want []DiscoveredManifest) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("DiscoverManifests() =\n%+v\nwant\n%+v", got, want)
	}
}

func dependencyNames(deps []Dependency) []string {
	names := make([]string, 0, len(deps))
	for _, dep := range deps {
		names = append(names, dep.Name)
	}
	return names
}

func TestDiscoverManifestsRequirementsIncludes(t *testing.T) {
	reader := mapFSReader(map[string]string{
		"requirements.txt": "-r deps/base.txt\n-c pins.txt\nrequests>=2\n",
		"deps/base.txt":    "flask\n",
		"pins.txt":         "urllib3<2\n",
	})

	found, warnings := DiscoverManifests(reader)
	if len(warnings) != 0 {
		t.Fatalf("DiscoverManifests warnings: %v", warnings)
	}
	assertDiscovered(t, found, []DiscoveredManifest{
		{Path: "deps/base.txt", Ecosystem: "pypi", Kind: Manifest, IncludedBy: "requirements.txt"},
		{Path: "pins.txt", Ecosystem: "pypi", Kind: Supplement, IncludedBy: "requirements.txt"},
		{Path: "requirements.txt", Ecosystem: "pypi", Kind: Manifest},
	})

	names := make(map[Kind][]string)
	for _, item := range found {
		content, err := reader.ReadFile(item.Path)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Parse("requirements.txt", content)
		if err != nil {
			t.Fatal(err)
		}
		names[item.Kind] = append(names[item.Kind], dependencyNames(result.Dependencies)...)
	}
	if want := []string{"flask", "requests"}; !slices.Equal(names[Manifest], want) {
		t.Errorf("required packages = %v, want %v", names[Manifest], want)
	}
	if want := []string{"urllib3"}; !slices.Equal(names[Supplement], want) {
		t.Errorf("constrained packages = %v, want %v", names[Supplement], want)
	}
}

func TestDiscoverManifestsNestedRequirementsIncludes(t *testing.T) {
	reader := &recordingReader{FSReader: mapFSReader(map[string]string{
		"requirements.txt":     "-r deps/web.txt\n",
		"deps/web.txt":         "-r common/base.txt\n-c ../pins.txt\n",
		"deps/common/base.txt": "-r ../web.txt\n-r ../../requirements.txt\n",
		// As in pip, -r inside a constraints file still names requirements.
		"pins.txt":  "-r extra.txt\n-c pins.txt\n",
		"extra.txt": "idna\n",
	})}

	found, warnings := DiscoverManifests(reader)
	if len(warnings) != 0 {
		t.Fatalf("DiscoverManifests warnings: %v", warnings)
	}
	assertDiscovered(t, found, []DiscoveredManifest{
		{Path: "deps/common/base.txt", Ecosystem: "pypi", Kind: Manifest, IncludedBy: "deps/web.txt"},
		{Path: "deps/web.txt", Ecosystem: "pypi", Kind: Manifest, IncludedBy: "requirements.txt"},
		{Path: "extra.txt", Ecosystem: "pypi", Kind: Manifest, IncludedBy: "pins.txt"},
		{Path: "pins.txt", Ecosystem: "pypi", Kind: Supplement, IncludedBy: "deps/web.txt"},
		{Path: "requirements.txt", Ecosystem: "pypi", Kind: Manifest},
	})
	for _, item := range found {
		if count := countOf(reader.read, item.Path); count != 1 {
			t.Errorf("%s was read %d times, want once", item.Path, count)
		}
	}
}

func countOf(values []string, value string) int {
	count := 0
	for _, v := range values {
		if v == value {
			count++
		}
	}
	return count
}

func TestDiscoverManifestsIncludeOfFileFoundByName(t *testing.T) {
	// pip-tools layers use a compiled file as the constraints of the next one.
	found, warnings := DiscoverManifests(mapFSReader(map[string]string{
		"requirements.txt":     "flask==3.0.0\n",
		"requirements-dev.in":  "-c requirements.txt\npytest\n",
		"requirements-all.txt": "-r requirements.txt\n",
	}))
	if len(warnings) != 0 {
		t.Fatalf("DiscoverManifests warnings: %v", warnings)
	}
	assertDiscovered(t, found, []DiscoveredManifest{
		{Path: "requirements-all.txt", Ecosystem: "pypi", Kind: Manifest},
		{Path: "requirements-dev.in", Ecosystem: "pypi", Kind: Manifest},
		{Path: "requirements.txt", Ecosystem: "pypi", Kind: Manifest},
		{Path: "requirements.txt", Ecosystem: "pypi", Kind: Supplement, IncludedBy: "requirements-dev.in"},
	})
}

func TestDiscoverManifestsMissingRequirementsInclude(t *testing.T) {
	found, warnings := DiscoverManifests(mapFSReader(map[string]string{
		"requirements.txt": "-r deps/gone.txt\n-r deps/base.txt\n",
		"deps/base.txt":    "flask\n",
	}))
	assertDiscovered(t, found, []DiscoveredManifest{
		{Path: "deps/base.txt", Ecosystem: "pypi", Kind: Manifest, IncludedBy: "requirements.txt"},
		{Path: "requirements.txt", Ecosystem: "pypi", Kind: Manifest},
	})
	if len(warnings) != 1 || !errors.Is(warnings[0], fs.ErrNotExist) ||
		!strings.Contains(warnings[0].Error(), `requirements.txt: reading included file "deps/gone.txt"`) {
		t.Errorf("DiscoverManifests warnings = %v", warnings)
	}
}

func TestDiscoverManifestsRequirementsIncludeOutsideRepository(t *testing.T) {
	for _, target := range []string{
		"../shared.txt",
		"deps/../../shared.txt",
		"/etc/shared.txt",
		`C:\shared.txt`,
		"file:///etc/shared.txt",
		"https://example.test/shared.txt",
	} {
		t.Run(target, func(t *testing.T) {
			reader := &recordingReader{FSReader: mapFSReader(map[string]string{
				"requirements.txt": "-r " + target + "\nflask\n",
			})}
			found, warnings := DiscoverManifests(reader)
			assertDiscovered(t, found, []DiscoveredManifest{
				{Path: "requirements.txt", Ecosystem: "pypi", Kind: Manifest},
			})
			if len(warnings) != 1 || !strings.Contains(warnings[0].Error(), "outside the repository") {
				t.Errorf("DiscoverManifests warnings = %v", warnings)
			}
			for _, name := range reader.read {
				if strings.Contains(name, "shared") {
					t.Errorf("discovery read %q", name)
				}
			}
		})
	}
}

func TestParseRequirementsIncludes(t *testing.T) {
	result := parsePython(t, "requirements.txt", `-r base.txt
-rcompact.txt
--requirement long.txt  # comment
--requirement=equals.txt
-r "my file.txt"
-c pins.txt
--constraint '../pins/all.txt'
-r https://user:secret@example.test/remote.txt
-r
-r ""
-e ./local
--require-hashes
--extra-index-url https://example.test/simple
requests>=2
`)
	want := []Include{
		{Path: "base.txt"},
		{Path: "compact.txt"},
		{Path: "long.txt"},
		{Path: "equals.txt"},
		{Path: "my file.txt"},
		{Path: "pins.txt", Constraint: true},
		{Path: "../pins/all.txt", Constraint: true},
		{Path: "https://example.test/remote.txt"},
	}
	if !slices.Equal(result.Includes, want) {
		t.Errorf("includes =\n%+v\nwant\n%+v", result.Includes, want)
	}
	if want := []string{"requests"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Errorf("dependencies = %v, want %v", dependencyNames(result.Dependencies), want)
	}
}
