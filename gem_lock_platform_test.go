package manifests

import (
	"reflect"
	"testing"
)

type gemLockEntry struct{ name, version, purl, integrity string }

func parseGemLockEntries(t *testing.T, content string) []gemLockEntry {
	t.Helper()
	result, err := Parse("Gemfile.lock", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	var entries []gemLockEntry
	for _, dep := range result.Dependencies {
		entries = append(entries, gemLockEntry{dep.Name, dep.Version, dep.PURL, dep.Integrity})
	}
	return entries
}

func TestGemfileLockPlatformPURLs(t *testing.T) {
	got := parseGemLockEntries(t, `GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.16.5-arm64-darwin)
    nokogiri (1.16.5-x86_64-linux)

PLATFORMS
  arm64-darwin
  x86_64-linux

DEPENDENCIES
  nokogiri
`)
	want := []gemLockEntry{
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5?platform=arm64-darwin", ""},
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5?platform=x86_64-linux", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %+v", got)
	}
}

func TestGemfileLockPlatformChecksums(t *testing.T) {
	got := parseGemLockEntries(t, `GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.16.5)
    nokogiri (1.16.5-arm64-darwin)
    nokogiri (1.16.5-x86_64-linux)

DEPENDENCIES
  nokogiri

CHECKSUMS
  nokogiri (1.16.5) sha256=aaaa
  nokogiri (1.16.5-arm64-darwin) sha256=bbbb
  nokogiri (1.16.5-x86_64-linux) sha256=cccc
`)
	want := []gemLockEntry{
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5", "sha256-aaaa"},
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5?platform=arm64-darwin", "sha256-bbbb"},
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5?platform=x86_64-linux", "sha256-cccc"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %+v", got)
	}
}

func TestGemfileLockPlatformPrivateRegistry(t *testing.T) {
	got := parseGemLockEntries(t, `GEM
  remote: https://gems.example.com/
  specs:
    nokogiri (1.16.5-x86_64-linux)
    nokogiri (1.16.5-x86_64-linux)

DEPENDENCIES
  nokogiri
`)
	want := []gemLockEntry{
		{"nokogiri", "1.16.5", "pkg:gem/nokogiri@1.16.5?platform=x86_64-linux&repository_url=https:%2F%2Fgems.example.com%2F", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %+v", got)
	}
}
