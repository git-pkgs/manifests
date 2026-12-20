package manifests

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Lockfiles whose parsers read line by line through core.ForEachLine. A
// CRLF copy of each must give the same dependencies as the LF original
// (issue #208: a CRLF pnpm-lock.yaml parsed to zero dependencies).
func TestCRLFLockfilesParseLikeTheirLFOriginals(t *testing.T) {
	fixtures := []string{
		"testdata/npm/pnpm-lock.yaml",
		"testdata/npm/pnpm-lockfile-version-5/pnpm-lock.yaml",
		"testdata/npm/pnpm-lockfile-version-6/pnpm-lock.yaml",
		"testdata/npm/pnpm-lockfile-version-9/pnpm-lock.yaml",
		"testdata/npm/pnpm-shrinkwrap/shrinkwrap.yaml",
		"testdata/misc/nextjs/pnpm-lock.yaml",
		"testdata/cargo/Cargo.lock",
		"testdata/misc/ripgrep/Cargo.lock",
		"testdata/misc/trivy/Cargo.lock",
		"testdata/cpan/cpanfile.snapshot",
		"testdata/crystal/shard.lock",
	}
	for _, path := range fixtures {
		t.Run(path, func(t *testing.T) {
			lf, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(lf), "\r") {
				t.Fatalf("%s already has a carriage return", path)
			}
			name := filepath.Base(path)
			want, err := Parse(name, lf)
			if err != nil {
				t.Fatal(err)
			}
			if len(want.Dependencies) == 0 {
				t.Fatalf("%s parses to no dependencies with LF endings", path)
			}
			got, err := Parse(name, []byte(strings.ReplaceAll(string(lf), "\n", "\r\n")))
			if err != nil {
				t.Fatalf("CRLF copy: %v", err)
			}
			if !reflect.DeepEqual(dependencyStrings(got.Dependencies), dependencyStrings(want.Dependencies)) {
				t.Errorf("CRLF copy gives %d dependencies, LF gives %d, or they differ",
					len(got.Dependencies), len(want.Dependencies))
			}
		})
	}
}

func dependencyStrings(deps []Dependency) []string {
	out := make([]string, len(deps))
	for i, dep := range deps {
		out[i] = fmt.Sprintf("%+v", dep)
	}
	sort.Strings(out)
	return out
}
