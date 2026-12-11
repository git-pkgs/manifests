package gem

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

type expectedDep struct {
	version string
	scope   core.Scope
}

func assertDepsWithScopes(t *testing.T, parser core.Parser, fixture string, filename string, wantCount int, expected map[string]expectedDep) {
	t.Helper()

	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	res, err := parser.Parse(filename, content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != wantCount {
		t.Fatalf("expected %d dependencies, got %d", wantCount, len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", name, dep.Scope, exp.scope)
		}
	}
}

func TestGemfile(t *testing.T) {
	assertDepsWithScopes(t, &gemfileParser{}, "../../testdata/gem/Gemfile", "Gemfile", 11, map[string]expectedDep{
		"oj":             {"", core.Runtime},
		"rails":          {"4.2.0", core.Runtime},
		"leveldb-ruby":   {"0.15", core.Runtime},
		"nokogiri":       {"~> 1.6", core.Runtime},
		"rack":           {">= 2.0", core.Runtime},
		"json":           {"< 3.0", core.Runtime},
		"spring":         {"", core.Development},
		"thin":           {"", core.Development},
		"puma":           {"", core.Runtime}, // production group maps to runtime
		"rails_12factor": {"", core.Runtime},
		"bugsnag":        {"", core.Runtime},
	})
}

func TestExtractGemDecl(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		wantName    string
		wantVersion string
	}{
		{
			name:        "exact version",
			line:        `gem "x", "1.2.3"`,
			wantName:    "x",
			wantVersion: "1.2.3",
		},
		{
			name:        "pessimistic version",
			line:        `gem "x", "~> 1.2"`,
			wantName:    "x",
			wantVersion: "~> 1.2",
		},
		{
			name:        "multiple version constraints",
			line:        `gem "rails", ">= 6.0", "< 7.0"`,
			wantName:    "rails",
			wantVersion: ">= 6.0, < 7.0",
		},
		{
			name:     "git keyword",
			line:     `gem "foo", git: "https://github.com/o/r"`,
			wantName: "foo",
		},
		{
			name:     "path keyword",
			line:     `gem "foo", path: "../foo"`,
			wantName: "foo",
		},
		{
			name:     "github and branch keywords",
			line:     `gem "foo", github: "o/r", branch: "main"`,
			wantName: "foo",
		},
		{
			name:     "require keyword",
			line:     `gem "foo", require: "foo/bar"`,
			wantName: "foo",
		},
		{
			name:     "hash rocket git keyword",
			line:     `gem "foo", :git => "https://github.com/o/r"`,
			wantName: "foo",
		},
		{
			name:        "version followed by keyword",
			line:        `gem "foo", "1.2.3", require: "foo/bar"`,
			wantName:    "foo",
			wantVersion: "1.2.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, version, ok := extractGemDecl(tt.line)
			if !ok {
				t.Fatal("extractGemDecl returned ok = false")
			}
			if name != tt.wantName {
				t.Errorf("name = %q, want %q", name, tt.wantName)
			}
			if version != tt.wantVersion {
				t.Errorf("version = %q, want %q", version, tt.wantVersion)
			}
		})
	}
}

func TestGemfileGroups(t *testing.T) {
	assertDepsWithScopes(t, &gemfileParser{}, "../../testdata/gem/GemfileGroups", "Gemfile", 10, map[string]expectedDep{
		"rake":      {"", core.Runtime},
		"rubocop":   {"", core.Development},
		"minitest":  {"", core.Test},
		"ruby-prof": {"", core.Optional},    // group :prof, optional: true
		"stackprof": {"", core.Optional},    // group :extra, :optional => true
		"simplecov": {"", core.Runtime},     // optional: false, unmapped group name
		"yard":      {"", core.Development}, // inline group: :development
		"webmock":   {"~> 3.0", core.Test},  // inline :group => :test with version
		"listen":    {"", core.Development}, // inline groups: [:development, :test]
		"irb":       {"", core.Runtime},     // inline group: :repl (unmapped)
	})
}

func TestGemfileLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/Gemfile.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages from GEM specs with exact versions
	expected := map[string]struct {
		version string
		direct  bool
	}{
		"CFPropertyList": {"2.3.1", false},
		"actionmailer":   {"4.2.3", false},
		"googleauth":     {"0.4.1", false},
		"hashie":         {"3.4.2", false},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
	}

	// Note: DEPENDENCIES section lists direct res.Dependencies but without versions
	// Parser extracts from GEM specs which has resolved versions
}

func TestGemfileLockWithChecksums(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/Gemfile-with-checksums.lock")
	if err != nil {
		t.Skipf("fixture not found: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages from GEM specs with versions and integrities from CHECKSUMS
	expected := map[string]struct {
		version   string
		integrity string
	}{
		"builder":         {"3.3.0", "sha256-497918d2f9dca528fdca4b88d84e4ef4387256d984b8154e9d5d3fe5a9c8835f"},
		"concurrent-ruby": {"1.3.6", "sha256-6b56837e1e7e5292f9864f34b69c5a2cbc75c0cf5338f1ce9903d10fa762d5ab"},
		"rack":            {"3.1.12", "sha256-40fcf876bb900016613cc330a7c331159c5bdc6f8bb60efdd9c4c0ba80e2ea0f"},
		"rake":            {"13.2.1", "sha256-46cb38dae65d7d74b6020a4ac9d48afed8eb8149c040eccf0523bec91907059d"},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if dep.Integrity != exp.integrity {
			t.Errorf("%s integrity = %q, want %q", name, dep.Integrity, exp.integrity)
		}
	}
}

func TestGemspec(t *testing.T) {
	assertDepsWithScopes(t, &gemspecParser{}, "../../testdata/gem/devise.gemspec", "devise.gemspec", 6, map[string]expectedDep{
		"warden":      {"~> 1.2.3", core.Runtime},
		"orm_adapter": {"~> 0.1", core.Development},
		"bcrypt":      {"~> 3.0", core.Runtime},
		"thread_safe": {"~> 0.1", core.Runtime},
		"railties":    {">= 3.2.6", core.Runtime}, // parser only captures first constraint
		"responders":  {"", core.Runtime},
	})
}

func TestGemsRb(t *testing.T) {
	// gems.rb is an alternative name for Gemfile with identical format
	assertDepsWithScopes(t, &gemfileParser{}, "../../testdata/gem/gems.rb", "gems.rb", 11, map[string]expectedDep{
		"oj":             {"", core.Runtime},
		"rails":          {"4.2.0", core.Runtime},
		"leveldb-ruby":   {"0.15", core.Runtime},
		"nokogiri":       {"~> 1.6", core.Runtime},
		"rack":           {">= 2.0", core.Runtime},
		"json":           {"< 3.0", core.Runtime},
		"spring":         {"", core.Development},
		"thin":           {"", core.Development},
		"puma":           {"", core.Runtime},
		"rails_12factor": {"", core.Runtime},
		"bugsnag":        {"", core.Runtime},
	})
}

func TestGemfileLockLineEndings(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/GemfileLineEndings.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Single package
	if dep, ok := depMap["rails"]; !ok {
		t.Error("expected rails dependency")
	} else if dep.Version != "5.2.3" {
		t.Errorf("rails version = %q, want %q", dep.Version, "5.2.3")
	}
}

func TestGemfileLockWithBundler(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/GemfileWithBundler.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 4 {
		t.Fatalf("expected 4 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 4 packages from GEM specs (same as Gemfile.lock)
	expected := map[string]string{
		"CFPropertyList": "2.3.1",
		"actionmailer":   "4.2.3",
		"googleauth":     "0.4.1",
		"hashie":         "3.4.2",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestMastodonGemfileLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/mastodon/Gemfile.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Real-world mastodon lockfile has ~350 packages
	if len(res.Dependencies) < 300 {
		t.Fatalf("expected at least 300 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with exact versions
	expected := map[string]string{
		"actioncable":              "8.0.3",
		"actionmailer":             "8.0.3",
		"actionpack":               "8.0.3",
		"activemodel":              "8.0.3",
		"activerecord":             "8.0.3",
		"activesupport":            "8.0.3",
		"addressable":              "2.8.8",
		"nokogiri":                 "1.18.10",
		"rack":                     "3.2.4",
		"rails":                    "8.0.3",
		"webpush":                  "1.1.0", // GIT source
		"active_model_serializers": "0.10.16",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestGemfileLockWithPlatforms(t *testing.T) {
	content, err := os.ReadFile("../../testdata/gem/GemfileWithPlatforms.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gemfileLockParser{}
	res, err := parser.Parse("Gemfile.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Each platform gem is its own locked file; the platform goes in the purl, not the version.
	type entry struct{ name, version, purl string }
	want := []entry{
		{"commonmarker", "2.4.0", ""},
		{"commonmarker", "2.4.0", "pkg:gem/commonmarker@2.4.0?platform=arm64-darwin"},
		{"commonmarker", "2.4.0", "pkg:gem/commonmarker@2.4.0?platform=x86_64-darwin"},
		{"commonmarker", "2.4.0", "pkg:gem/commonmarker@2.4.0?platform=x86_64-linux"},
		{"nokogiri", "1.18.0", ""},
		{"nokogiri", "1.18.0", "pkg:gem/nokogiri@1.18.0?platform=aarch64-linux"},
		{"nokogiri", "1.18.0", "pkg:gem/nokogiri@1.18.0?platform=arm64-darwin"},
		{"nokogiri", "1.18.0", "pkg:gem/nokogiri@1.18.0?platform=x86_64-darwin"},
		{"nokogiri", "1.18.0", "pkg:gem/nokogiri@1.18.0?platform=x86_64-linux"},
		{"sassc", "2.4.0", ""},
		{"sassc", "2.4.0", "pkg:gem/sassc@2.4.0?platform=x86_64-linux-gnu"},
		{"google-protobuf", "4.30.0", ""},
		{"google-protobuf", "4.30.0", "pkg:gem/google-protobuf@4.30.0?platform=x86_64-linux"},
		{"ffi", "1.17.0", ""},
		{"ffi", "1.17.0", "pkg:gem/ffi@1.17.0?platform=java"},
		{"grpc", "1.70.0", ""},
		{"grpc", "1.70.0", "pkg:gem/grpc@1.70.0?platform=x86_64-linux-musl"},
		{"prerelease-gem", "1.0.0-beta", ""}, // a pre-release suffix is not a platform
	}
	var got []entry
	for _, d := range res.Dependencies {
		got = append(got, entry{d.Name, d.Version, d.PURL})
		if !d.Direct {
			t.Errorf("%s should be direct", d.Name)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %+v", got)
	}
}
