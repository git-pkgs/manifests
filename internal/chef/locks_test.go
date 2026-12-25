package chef

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func depsByName(t *testing.T, result *core.Result) map[string]core.Dependency {
	t.Helper()
	byName := make(map[string]core.Dependency, len(result.Dependencies))
	for _, dependency := range result.Dependencies {
		if _, duplicate := byName[dependency.Name]; duplicate {
			t.Errorf("duplicate dependency %q", dependency.Name)
		}
		byName[dependency.Name] = dependency
	}
	return byName
}

func TestBerksfileLockParser(t *testing.T) {
	t.Parallel()

	content := readChefFixture(t, "../../testdata/chef/Berksfile.lock")
	result, err := (&berksfileLockParser{}).Parse("Berksfile.lock", content)
	if err != nil {
		t.Fatal(err)
	}
	deps := depsByName(t, result)
	if len(deps) != 5 {
		t.Fatalf("got %d dependencies, want the 5 GRAPH entries: %+v", len(deps), result.Dependencies)
	}
	for name, version := range map[string]string{
		"apt": "7.4.0", "company_base": "2.0.0", "compat_resource": "12.19.1", "local_users": "0.3.0", "ntp": "1.0.0",
	} {
		if deps[name].Version != version {
			t.Errorf("%s version = %q, want locked %q", name, deps[name].Version, version)
		}
	}
	if !deps["apt"].Direct || deps["compat_resource"].Direct {
		t.Errorf("apt is requested and compat_resource is only a graph dependency: %+v / %+v", deps["apt"], deps["compat_resource"])
	}
	if !deps["compat_resource"].DirectKnown {
		t.Error("the lockfile establishes directness")
	}
	if got := deps["apt"].Requests; len(got) != 1 || got[0].Constraint != "~> 7.0" {
		t.Errorf("apt requests = %+v, want the Berksfile constraint", got)
	}
	wantGit := core.Source{Kind: core.SourceGit, Value: "https://github.com/example/company_base.git",
		Ref: "1111111111111111111111111111111111111111", Tag: "v2.0.0"}
	if deps["company_base"].Source != wantGit {
		t.Errorf("company_base source = %+v, want %+v", deps["company_base"].Source, wantGit)
	}
	if got := deps["local_users"].Source; got.Kind != core.SourcePath || got.Value != "../local_users" {
		t.Errorf("local_users source = %+v, want the path", got)
	}
	if got := deps["compat_resource"].Source; got != (core.Source{}) {
		t.Errorf("a registry cookbook has no explicit source, got %+v", got)
	}
}

func TestBerksfileLockParserToleratesOddInput(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"empty":              "",
		"only dependencies":  "DEPENDENCIES\n  apt (~> 7.0)\n",
		"unknown section":    "SOMETHING\n  apt (1.0.0)\n",
		"crlf":               "DEPENDENCIES\r\n  apt\r\n\r\nGRAPH\r\n  apt (7.4.0)\r\n",
		"option before name": "DEPENDENCIES\n    git: x\n  apt\n",
	} {
		result, err := (&berksfileLockParser{}).Parse("Berksfile.lock", []byte(content))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		switch name {
		case "only dependencies":
			if len(result.Dependencies) != 1 || result.Dependencies[0].Version != "" || !result.Dependencies[0].Direct {
				t.Errorf("%s: a requested cookbook missing from GRAPH is still reported, got %+v", name, result.Dependencies)
			}
		case "crlf":
			if len(result.Dependencies) != 1 || result.Dependencies[0].Version != "7.4.0" {
				t.Errorf("%s: got %+v", name, result.Dependencies)
			}
		case "empty", "unknown section":
			if len(result.Dependencies) != 0 {
				t.Errorf("%s: got %+v", name, result.Dependencies)
			}
		}
	}
}

func TestPolicyfileParser(t *testing.T) {
	t.Parallel()

	content := readChefFixture(t, "../../testdata/chef/Policyfile.rb")
	result, err := (&policyfileParser{}).Parse("Policyfile.rb", content)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "base" {
		t.Errorf("name = %q", result.Name)
	}
	if len(result.Sources) != 2 || result.Sources[0].Value != "https://supermarket.chef.io" ||
		result.Sources[1].Value != "https://chef.example.test/organizations/acme" {
		t.Errorf("sources = %+v", result.Sources)
	}
	deps := depsByName(t, result)
	if _, ok := deps["dynamic"]; ok {
		t.Error("a cookbook with a non-literal argument must be skipped")
	}
	if deps["after_dynamic"].Version != ">= 2.0" {
		t.Errorf("a dynamic declaration must not hide the next literal one: %+v", deps)
	}
	if deps["apt"].Version != "~> 7.0" || deps["ntp"].Version != "<= 1.0.0" {
		t.Errorf("constraints = %+v / %+v", deps["apt"], deps["ntp"])
	}
	if got := deps["company_base"].Source; got.Kind != core.SourceGit || got.Tag != "v2.0.0" {
		t.Errorf("company_base source = %+v", got)
	}
	if got := deps["local_users"].Source; got.Kind != core.SourcePath || got.Value != "cookbooks/local_users" {
		t.Errorf("local_users source = %+v", got)
	}
	if len(result.Declarations) != len(result.Dependencies) {
		t.Errorf("declarations = %d, dependencies = %d", len(result.Declarations), len(result.Dependencies))
	}
}

func TestPolicyfileLockParser(t *testing.T) {
	t.Parallel()

	content := readChefFixture(t, "../../testdata/chef/Policyfile.lock.json")
	result, err := (&policyfileLockParser{}).Parse("Policyfile.lock.json", content)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, dependency := range result.Dependencies {
		names = append(names, dependency.Name)
	}
	if want := []string{"apt", "company_base", "compat_resource", "local_users"}; len(names) != len(want) {
		t.Fatalf("names = %v, want sorted %v", names, want)
	} else {
		for i := range want {
			if names[i] != want[i] {
				t.Fatalf("names = %v, want sorted %v", names, want)
			}
		}
	}
	deps := depsByName(t, result)
	for name, dependency := range deps {
		if dependency.Direct || dependency.DirectKnown || len(dependency.Requests) != 0 {
			t.Errorf("%s: chef-cli lists every solved cookbook in solution_dependencies, so directness is unknown: %+v", name, dependency)
		}
	}
	if deps["apt"].Version != "7.4.0" {
		t.Errorf("apt = %+v", deps["apt"])
	}
	if deps["compat_resource"].RegistryURL != "https://chef.example.test/organizations/acme" {
		t.Errorf("compat_resource registry url = %q, want the chef_server option", deps["compat_resource"].RegistryURL)
	}
	if deps["apt"].RegistryURL != "https://supermarket.chef.io/api/v1/cookbooks/apt/versions/7.4.0/download" {
		t.Errorf("apt registry url = %q", deps["apt"].RegistryURL)
	}
	wantGit := core.Source{Kind: core.SourceGit, Value: "https://github.com/example/company_base.git",
		Ref: "1111111111111111111111111111111111111111", Tag: "v2.0.0"}
	if deps["company_base"].Source != wantGit {
		t.Errorf("company_base source = %+v", deps["company_base"].Source)
	}
	if got := deps["local_users"].Source; got.Kind != core.SourcePath || got.Value != "cookbooks/local_users" {
		t.Errorf("local_users source = %+v", got)
	}
}

func TestPolicyfileLockParserErrorsAndOddShapes(t *testing.T) {
	t.Parallel()

	_, err := (&policyfileLockParser{}).Parse("Policyfile.lock.json", []byte(`{"cookbook_locks":`))
	var parseError *core.ParseError
	if !errors.As(err, &parseError) {
		t.Fatalf("invalid JSON must be a ParseError, got %v", err)
	}
	result, err := (&policyfileLockParser{}).Parse("Policyfile.lock.json", []byte(
		`{"cookbook_locks":{"good":{"version":"1.0.0"},"bad":"text","":{"version":"9"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "good" || result.Dependencies[0].DirectKnown {
		t.Errorf("got %+v, want only the valid lock and no directness without solution_dependencies", result.Dependencies)
	}
}

func TestPolicyfileLockRegistryURLOptions(t *testing.T) {
	t.Parallel()

	result, err := (&policyfileLockParser{}).Parse("Policyfile.lock.json", []byte(`{"cookbook_locks":{
		"a":{"version":"1","source_options":{"artifactory":"https://artifactory.example.test/api/chef/x","version":"1"}},
		"b":{"version":"2","source_options":{"chef_server":"https://chef.example.test/organizations/acme","version":"2"}},
		"c":{"version":"3","source_options":{"artifactserver":"https://supermarket.example.test/c","version":"3"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	deps := depsByName(t, result)
	for name, want := range map[string]string{
		"a": "https://artifactory.example.test/api/chef/x",
		"b": "https://chef.example.test/organizations/acme",
		"c": "https://supermarket.example.test/c",
	} {
		if deps[name].RegistryURL != want {
			t.Errorf("%s registry url = %q, want %q", name, deps[name].RegistryURL, want)
		}
	}
}

func TestBerksfileLockWithMetadata(t *testing.T) {
	t.Parallel()

	content := readChefFixture(t, "../../testdata/chef/metadata-cookbook/Berksfile.lock")
	result, err := (&berksfileLockParser{}).Parse("Berksfile.lock", content)
	if err != nil {
		t.Fatal(err)
	}
	deps := depsByName(t, result)
	if _, ok := deps["base_cookbook"]; ok {
		t.Error("the cookbook that owns the Berksfile is not its own dependency")
	}
	if len(deps) != 3 {
		t.Fatalf("got %+v, want apt, company_base and ntp", result.Dependencies)
	}
	for name, constraint := range map[string]string{"apt": "~> 7.0", "company_base": ">= 0.0.0", "ntp": "<= 1.0.0"} {
		dependency := deps[name]
		if !dependency.Direct || !dependency.DirectKnown {
			t.Errorf("%s must be direct: %+v", name, dependency)
		}
		if len(dependency.Requests) != 1 || dependency.Requests[0].Constraint != constraint {
			t.Errorf("%s requests = %+v, want constraint %q", name, dependency.Requests, constraint)
		}
	}
	if deps["apt"].Version != "7.4.0" || deps["company_base"].Version != "2.0.0" {
		t.Errorf("locked versions = %q %q", deps["apt"].Version, deps["company_base"].Version)
	}
}

func TestBerksfileLockErrorNamesTheFile(t *testing.T) {
	t.Parallel()

	_, err := (&berksfileLockParser{}).Parse("cookbooks/x/Berksfile.lock", []byte("DEPENDENCIES\n  "+strings.Repeat("a", 17*1024*1024)))
	var parseError *core.ParseError
	if !errors.As(err, &parseError) || parseError.Filename != "cookbooks/x/Berksfile.lock" {
		t.Fatalf("got %v, want a ParseError for the file that was passed", err)
	}
}

func TestPolicyfileDefaultSourceKinds(t *testing.T) {
	t.Parallel()

	result, err := (&policyfileParser{}).Parse("Policyfile.rb", []byte(`name 'x'
default_source :chef_repo, '../cookbooks'
default_source :supermarket
default_source :chef_server, 'https://chef.example.test/organizations/acme'
default_source :artifactory, 'https://artifactory.example.test/api/chef/chef'
default_source :delivery_supermarket, 'https://supermarket.example.test'
default_source :unknown, 'https://nope.example.test'
`))
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, source := range result.Sources {
		if source.Kind != core.SourceRegistry {
			t.Errorf("source %+v must be a registry", source)
		}
		values = append(values, source.Value)
	}
	want := []string{
		"https://supermarket.chef.io",
		"https://chef.example.test/organizations/acme",
		"https://artifactory.example.test/api/chef/chef",
		"https://supermarket.example.test",
	}
	if !slices.Equal(values, want) {
		t.Errorf("sources = %v, want %v (a :chef_repo directory is not a registry)", values, want)
	}
}
