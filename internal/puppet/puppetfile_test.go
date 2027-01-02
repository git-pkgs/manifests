package puppet

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func parse(t *testing.T, content string) *core.Result {
	t.Helper()
	result, err := (&puppetfileParser{}).Parse("Puppetfile", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

type module struct {
	name    string
	version string
	source  core.Source
}

func modules(result *core.Result) []module {
	var out []module
	for _, dep := range result.Dependencies {
		out = append(out, module{dep.Name, dep.Version, dep.Source})
	}
	return out
}

func TestPuppetfileFixture(t *testing.T) {
	content, err := os.ReadFile("../../testdata/puppet/Puppetfile")
	if err != nil {
		t.Fatal(err)
	}
	result := parse(t, string(content))
	want := []module{
		{"puppetlabs-stdlib", "9.4.1", core.Source{}},
		{"puppetlabs-concat", "9.0.2", core.Source{}},
		{"puppetlabs-ntp", "", core.Source{}},
		{"puppetlabs-firewall", "", core.Source{}},
		{"puppetlabs-apt", "9.1.0", core.Source{}},
		{"apache", "", core.Source{Kind: core.SourceGit, Value: "https://github.com/puppetlabs/puppetlabs-apache", Tag: "v12.0.0"}},
		{"hieradata", "", core.Source{Kind: core.SourceGit, Value: "git@git.example.com:organization/hieradata.git"}},
		{"puppetlabs-mysql", "", core.Source{Kind: core.SourceGit, Value: "https://github.com/puppetlabs/puppetlabs-mysql", Ref: "2098a17"}},
		{"site", "", core.Source{Kind: core.SourcePath, Value: "modules/site"}},
		{"internal", "", core.Source{Kind: core.SourceURL, Value: "https://repo.example.com/puppet/internal-1.0.0.tar.gz"}},
	}
	if got := modules(result); !reflect.DeepEqual(got, want) {
		t.Errorf("modules =\n%+v\nwant\n%+v", got, want)
	}
	if got := result.Dependencies[9].Integrity; got != "sha256-aedd6dc1a5136c6a1a1ec2f285df2a70b0fe4c9effb254b5a1f58116e4c1659e" {
		t.Errorf("tarball integrity = %q", got)
	}
	if len(result.Sources) != 1 || result.Sources[0] != (core.Source{Kind: core.SourceRegistry, Value: "https://forge.puppet.com"}) {
		t.Errorf("sources = %+v", result.Sources)
	}
	if len(result.Declarations) != len(want) || result.Declarations[5].Location != "mod/apache" ||
		result.Declarations[0].Location != "mod/puppetlabs-stdlib" {
		t.Errorf("declarations = %+v", result.Declarations)
	}
	for _, dep := range result.Dependencies {
		if !dep.Direct || dep.Scope != core.Runtime {
			t.Errorf("%s: direct = %v, scope = %q", dep.Name, dep.Direct, dep.Scope)
		}
	}
}

func TestPuppetfileModuleTypes(t *testing.T) {
	result := parse(t, `
moduledir '/etc/puppet/modules'
mod 'owner/local_mod', :local => true
mod 'branchy', :git => 'https://git.example.com/b.git', :tag => 'v1', :branch => 'main'
mod 'commit', git: 'https://git.example.com/c.git', commit: '83401079053dca11d61945bd9beef9ecf7576cbf'
mod('paren', :git => 'https://user:secret@git.example.com/p.git', :ref => 'HEAD')
mod 'puppetlabs/apache', '>= 1.0', '< 2.0'
mod 'sub', '~> 1.0', :git => 'https://github.com/fake/puppet-modules.git', :path => 'modules/apt'
mod 'gh', '1.2.3', :github_tarball => 'puppetlabs/puppetlabs-gh'
mod 'librarian_local', :path => 'vendor/librarian_local'
mod 'typed_local', type: :local
`)
	want := []module{
		{"owner-local_mod", "", core.Source{Kind: core.SourcePath, Value: "/etc/puppet/modules/local_mod"}},
		{"branchy", "", core.Source{Kind: core.SourceGit, Value: "https://git.example.com/b.git", Branch: "main"}},
		{"commit", "", core.Source{Kind: core.SourceGit, Value: "https://git.example.com/c.git", Ref: "83401079053dca11d61945bd9beef9ecf7576cbf"}},
		{"paren", "", core.Source{Kind: core.SourceGit, Value: "https://git.example.com/p.git", Ref: "HEAD"}},
		{"puppetlabs-apache", ">= 1.0, < 2.0", core.Source{}},
		{"sub", "~> 1.0", core.Source{Kind: core.SourceGit, Value: "https://github.com/fake/puppet-modules.git", Rel: "modules/apt"}},
		{"gh", "1.2.3", core.Source{Kind: core.SourceGitHub, Value: "puppetlabs/puppetlabs-gh"}},
		{"librarian_local", "", core.Source{Kind: core.SourcePath, Value: "vendor/librarian_local"}},
		{"typed_local", "", core.Source{Kind: core.SourcePath, Value: "/etc/puppet/modules/typed_local"}},
	}
	if got := modules(result); !reflect.DeepEqual(got, want) {
		t.Errorf("modules =\n%+v\nwant\n%+v", got, want)
	}
}

func TestPuppetfileSkipsUnknownModules(t *testing.T) {
	result := parse(t, `
base = 'https://git.example.com'
mod 'bare_forge', '1.0.0'
mod 'owner/dyn', "#{version}"
mod 'owner/var', version
mod 'dyn_git', :git => "#{base}/dyn_git.git"
mod 'svn', :svn => 'https://svn.example.com/trunk'
mod 'no_type', :version => '1.0.0'
mod 'owner/mixed', '1.0', type: 'forge', version: '1.0'
mod 'owner/bad.name', '1.0'
mod 'owner/ok' if ENV['X']
mod 'not_local', :local => false
mod 'owner/sym', :stable
if ENV['EXTRA']
  mod 'owner/conditional', '1.0'
end
['a', 'b'].each do |name|
  mod "owner/#{name}"
end
def helper
  mod 'owner/in_def'
end
mod 'owner/kept', '2.0'
`)
	want := []module{{"owner-kept", "2.0", core.Source{}}}
	if got := modules(result); !reflect.DeepEqual(got, want) {
		t.Errorf("modules = %+v, want %+v", got, want)
	}
}

func TestPuppetfileIgnoresCommentsAndHeredocs(t *testing.T) {
	result := parse(t, `# mod 'owner/commented', '1.0'
=begin
mod 'owner/block_comment', '1.0'
=end
notes = <<~EOS
  mod 'owner/heredoc', '1.0'
EOS
mod 'owner/a', '1.0' # mod 'owner/trailing', '2.0'
mod 'owner/b', '1.0'; mod 'owner/c', '1.0'
mod "owner/d", "1.0 \"quoted\""
`)
	want := []module{
		{"owner-a", "1.0", core.Source{}},
		{"owner-b", "1.0", core.Source{}},
		{"owner-c", "1.0", core.Source{}},
		{"owner-d", `1.0 "quoted"`, core.Source{}},
	}
	if got := modules(result); !reflect.DeepEqual(got, want) {
		t.Errorf("modules = %+v, want %+v", got, want)
	}
}

func TestPuppetfileRecoversAfterUnclosedParenthesis(t *testing.T) {
	result := parse(t, "mod('owner/broken', '1.0'\nmod 'owner/valid', '2.0'\n")
	want := []module{{"owner-valid", "2.0", core.Source{}}}
	if got := modules(result); !reflect.DeepEqual(got, want) {
		t.Errorf("modules = %+v, want %+v", got, want)
	}
}

func TestPuppetfileRepeatedModules(t *testing.T) {
	result := parse(t, "mod 'owner/a', '1.0'\nmod 'owner-a', '2.0'\n")
	var locations []string
	for _, declaration := range result.Declarations {
		locations = append(locations, declaration.Location)
	}
	if want := []string{"mod/owner-a", "mod/owner-a/2"}; !reflect.DeepEqual(locations, want) {
		t.Errorf("locations = %q, want %q", locations, want)
	}
}

func FuzzPuppetfile(f *testing.F) {
	f.Add("mod 'a/b', '1.0'\n")
	f.Add("mod 'x', :git => 'u', :ref => 'r'\n")
	f.Add("x = <<~E\nmod 'a/b'\nE\n=begin\n")
	f.Add("mod('a/b'\n\"unterminated")
	f.Fuzz(func(t *testing.T, content string) {
		if _, err := (&puppetfileParser{}).Parse("Puppetfile", []byte(content)); err != nil {
			t.Fatal(err)
		}
	})
}
