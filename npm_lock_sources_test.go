package manifests

import (
	"reflect"
	"testing"
)

const (
	lockSourceA = "1111111111111111111111111111111111111111"
	lockSourceB = "2222222222222222222222222222222222222222"
	lockSourceC = "3333333333333333333333333333333333333333"
	lockSourceD = "4444444444444444444444444444444444444444"
	lockSourceE = "5555555555555555555555555555555555555555"
	lockSourceG = "6666666666666666666666666666666666666666"
	lockSourceH = "7777777777777777777777777777777777777777"
)

type lockSource struct {
	name, version, registryURL string
	source                     Source
	purl                       string
}

func lockSourceGit(name, version, repo, commit, vcsURL string) lockSource {
	return lockSource{name, version, "", Source{Kind: SourceGit, Value: repo, Ref: commit}, "pkg:npm/" + name + "@" + version + "?vcs_url=" + vcsURL + "%40" + commit}
}

// Credentials are removed, Git entries keep their own version and the
// registry a tarball came from becomes repository_url.
var lockSourceCredentialed = lockSource{
	"c", "2.0.0", "https://npm.example.com/c/-/c-2.0.0.tgz", Source{},
	"pkg:npm/c@2.0.0?repository_url=https:%2F%2Fnpm.example.com",
}

func TestYarnAndPnpmLockSources(t *testing.T) {
	sshA := lockSourceGit("a", "1.2.3", "git+ssh://git@github.com/owner/a.git", lockSourceA, "git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Fa.git")
	codeload := func(name, version, commit string) lockSource {
		url := "https://codeload.github.com/owner/" + name + "/tar.gz/" + commit
		return lockSource{name, version, "", Source{Kind: SourceURL, Value: url},
			"pkg:npm/" + name + "@" + version + "?download_url=https:%2F%2Fcodeload.github.com%2Fowner%2F" + name + "%2Ftar.gz%2F" + commit}
	}
	tests := []struct {
		fixture, filename string
		want              []lockSource
	}{
		{"testdata/npm/yarn-lock-sources/yarn.lock", "yarn.lock", []lockSource{
			sshA,
			lockSourceGit("b", "1.0.0", "git+https://github.com/owner/b.git", lockSourceB, "git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fb.git"),
			lockSourceCredentialed,
			{"d", "1.0.0", "https://registry.yarnpkg.com/d/-/d-1.0.0.tgz", Source{}, "pkg:npm/d@1.0.0?repository_url=https:%2F%2Fregistry.yarnpkg.com"},
			lockSourceGit("e", "1.0.0", "git+https://github.com/owner/e.git", lockSourceC, "git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fe.git"),
			codeload("f", "0.1.0", lockSourceD),
			// An ssh:// URL is Git, written with git+ like package-lock.json.
			lockSourceGit("g", "1.2.3", "git+ssh://git@github.com/owner/g.git", lockSourceA, "git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Fg.git"),
		}},
		{"testdata/npm/yarn-berry-sources/yarn.lock", "yarn.lock", []lockSource{
			{"@scope/b", "1.0.0", "", Source{Kind: SourceGit, Value: "git+https://github.com/owner/b.git", Ref: lockSourceB},
				"pkg:npm/%40scope/b@1.0.0?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fb.git%40" + lockSourceB},
			sshA,
			lockSourceCredentialed,
			{"d", "1.0.0", "", Source{}, "pkg:npm/d@1.0.0"},
			// A self-hosted repository written without .git is still Git.
			lockSourceGit("e", "0.2.0", "git+https://git.example.com/group/proj", lockSourceE, "git%2Bhttps:%2F%2Fgit.example.com%2Fgroup%2Fproj"),
			lockSourceGit("f", "1.2.3", "git+ssh://git@github.com/owner/f.git", lockSourceA, "git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Ff.git"),
		}},
		{"testdata/npm/pnpm-lock-sources/pnpm-lock.yaml", "pnpm-lock.yaml", []lockSource{
			sshA,
			codeload("b", "1.0.0", lockSourceB),
			lockSourceCredentialed,
			lockSourceGit("d", "0.1.0", "git+https://github.com/owner/d.git", lockSourceC, "git%2Bhttps:%2F%2Fgithub.com%2Fowner%2Fd.git"),
			{"e", "1.0.0", "", Source{}, "pkg:npm/e@1.0.0"},
			lockSourceGit("f", "0.2.0", "git+https://git.example.com/group/proj", lockSourceE, "git%2Bhttps:%2F%2Fgit.example.com%2Fgroup%2Fproj"),
			// Without a version field a URL key leaves Version empty, like a lockfileVersion 1 Git entry.
			{"g", "", "", Source{Kind: SourceGit, Value: "git+ssh://git@github.com/owner/g.git", Ref: lockSourceG},
				"pkg:npm/g?vcs_url=git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Fg.git%40" + lockSourceG},
			{"h", "", "", Source{Kind: SourceURL, Value: "https://codeload.github.com/owner/h/tar.gz/" + lockSourceH},
				"pkg:npm/h?download_url=https:%2F%2Fcodeload.github.com%2Fowner%2Fh%2Ftar.gz%2F" + lockSourceH},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			result := parseFixture(t, tt.fixture, tt.filename)
			var got []lockSource
			for _, dep := range result.Dependencies {
				got = append(got, lockSource{dep.Name, dep.Version, dep.RegistryURL, dep.Source, dep.PURL})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("dependencies =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}
