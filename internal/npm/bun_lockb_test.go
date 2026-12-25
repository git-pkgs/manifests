package npm

import (
	"encoding/binary"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestBunLockb(t *testing.T) {
	content, err := os.ReadFile("../../testdata/npm/bun-lockb/bun.lockb")
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&bunLockbParser{}).Parse("bun.lockb", content)
	if err != nil {
		t.Fatal(err)
	}
	registry := "https://registry.npmjs.org/"
	// The root, the util workspace and the file: package are skipped.
	want := []core.Dependency{
		{Name: "react", Version: "19.0.0-rc.1", DirectKnown: true, Scope: core.Runtime, Direct: true, RegistryURL: registry + "react/-/react-19.0.0-rc.1.tgz",
			Integrity: "sha512-NZKln+uyPuyHchzP07I6GGYFxdAoaKhehgpCa3ltJGzwE31OYumLeshGaitA1R/fS5d9D2qpZVwTFAr6zCLM9w=="},
		{Name: "ms", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceURL, Value: registry + "ms/-/ms-2.1.3.tgz"}},
		{Name: "isarray", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGitHub, Value: "juliangruber/isarray", Ref: "a63f292"}},
		{Name: "is-plain-obj", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGitHub, Value: "sindresorhus/is-plain-obj", Ref: "3b33a59"}},
		{Name: "is-number", Version: "7.0.0", DirectKnown: true, Scope: core.Runtime, Direct: true, RegistryURL: registry + "is-number/-/is-number-7.0.0.tgz",
			Integrity: "sha512-41Cifkg6e8TylSpdtTpeLVMqvSBEVzTttHvERD741+pnZ8ANv0004MRL43QKPDlK9cGvNp6NZWZUBlbGXYxxng=="},
		{Name: "@sindresorhus/is", Version: "4.6.0", DirectKnown: true, Scope: core.Runtime, Direct: true, RegistryURL: registry + "@sindresorhus/is/-/is-4.6.0.tgz",
			Integrity: "sha512-t09vSN3MdfsyCHoFcTRCH/iUtG7OJ0CsjzB8cjAmKc/va/kIgeDI/TxsigdncE/4be734m0cvIYwNaV4i2XqAw=="},
		{Name: "left-pad", Version: "1.3.0", DirectKnown: true, Scope: core.Development, Direct: true, RegistryURL: registry + "left-pad/-/left-pad-1.3.0.tgz",
			Integrity: "sha512-XI5MPzVNApjAyhQzphX8BkmKsKUxD4LdyK24iZeQGinBN9yTQT3bFlCBy/aVx2HrNcqQGsdot8ghrjyrvMCoEA=="},
		{Name: "is-odd", Version: "3.0.1", DirectKnown: true, Scope: core.Optional, Direct: true, RegistryURL: registry + "is-odd/-/is-odd-3.0.1.tgz",
			Integrity: "sha512-CQpnWPrDwmP1+SMHXZhtLtJv90yiyVfluGsX5iNCVkrhQtU3TQHsUWPG9wkdk9Lgd5yNpAg9jQEo90CBaXgWMA=="},
		// Only reached through the optional is-odd.
		{Name: "is-number", Version: "6.0.0", DirectKnown: true, Scope: core.Optional, RegistryURL: registry + "is-number/-/is-number-6.0.0.tgz",
			Integrity: "sha512-Wu1VHeILBK8KAWJUAiSZQX94GmOE45Rg6/538fKwiloUu21KncEkYGPqob2oSZ5mUT73vLGrHQjKw3KMPwfDzg=="},
		// A dependency of the util workspace.
		{Name: "escape-string-regexp", Version: "4.0.0", DirectKnown: true, Scope: core.Runtime, Direct: true, RegistryURL: registry + "escape-string-regexp/-/escape-string-regexp-4.0.0.tgz",
			Integrity: "sha512-TtpcNJ3XAzx3Gq8sWRzJaVajRs0uVxA2YAkdb1jm2YkPz4G6egUFAyA3n5vtEIZefPk5Wa4UXbKuS5fKkJWdgA=="},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies =\n%+v\nwant\n%+v", res.Dependencies, want)
	}
}

// bunTestLockb builds a bun.lockb in memory, writing long strings to string_bytes.
type bunTestLockb struct {
	strings      []byte
	rows         [][]byte
	dependencies []byte
	resolutions  []byte
}

func (b *bunTestLockb) str(s string) []byte {
	out := make([]byte, 8)
	if len(s) < 8 {
		copy(out, s)
		return out
	}
	binary.LittleEndian.PutUint32(out[0:], uint32(len(b.strings)))
	binary.LittleEndian.PutUint32(out[4:], uint32(len(s))|1<<31)
	b.strings = append(b.strings, s...)
	return out
}

// pkg adds a package row whose dependencies are given as behavior and target package id.
func (b *bunTestLockb) pkg(name string, tag byte, value []byte, deps ...[2]uint32) {
	row := make([]byte, 253)
	copy(row[0:], b.str(name))
	row[16] = tag
	copy(row[24:], value)
	binary.LittleEndian.PutUint32(row[80:], uint32(len(b.dependencies)/bunDependencySize))
	binary.LittleEndian.PutUint32(row[84:], uint32(len(deps)))
	binary.LittleEndian.PutUint32(row[88:], uint32(len(b.resolutions)/4))
	binary.LittleEndian.PutUint32(row[92:], uint32(len(deps)))
	for _, dep := range deps {
		external := make([]byte, bunDependencySize)
		external[16] = byte(dep[0])
		b.dependencies = append(b.dependencies, external...)
		b.resolutions = binary.LittleEndian.AppendUint32(b.resolutions, dep[1])
	}
	b.rows = append(b.rows, row)
}

// bytes lays the rows out column by column, dropping the scripts column when fields is 7.
func (b *bunTestLockb) bytes(fields int) []byte {
	out := []byte(bunLockbHeader)
	out = binary.LittleEndian.AppendUint32(out, bunLockbFormat)
	out = append(out, make([]byte, 40)...)
	out = binary.LittleEndian.AppendUint64(out, uint64(len(b.rows)))
	out = binary.LittleEndian.AppendUint64(out, 8)
	out = binary.LittleEndian.AppendUint64(out, uint64(fields))
	begin := uint64(len(out) + 16)
	var table []byte
	offset := 0
	for _, size := range bunPackageColumns[:fields] {
		for _, row := range b.rows {
			table = append(table, row[offset:offset+size]...)
		}
		offset += size
	}
	out = binary.LittleEndian.AppendUint64(out, begin)
	out = binary.LittleEndian.AppendUint64(out, begin+uint64(len(table)))
	out = append(out, table...)
	for _, buffer := range [][]byte{nil, nil, b.resolutions, b.dependencies, nil, b.strings} {
		start := uint64(len(out) + 16)
		out = binary.LittleEndian.AppendUint64(out, start)
		out = binary.LittleEndian.AppendUint64(out, start+uint64(len(buffer)))
		out = append(out, buffer...)
	}
	return out
}

func TestBunLockbResolutions(t *testing.T) {
	b := &bunTestLockb{}
	git := make([]byte, 56)
	copy(git[8:], b.str("https://git.example.com/team/lib.git"))
	copy(git[16:], b.str("v1.0.0"))
	copy(git[24:], b.str("0123456789abcdef0123456789abcdef01234567"))
	unresolved := make([]byte, 56)
	copy(unresolved[8:], b.str("https://git.example.com/team/other.git"))
	copy(unresolved[16:], b.str("main"))
	npm := make([]byte, 56)
	binary.LittleEndian.PutUint32(npm[8:], 1)
	binary.LittleEndian.PutUint32(npm[12:], 2)
	binary.LittleEndian.PutUint32(npm[16:], 3)
	copy(npm[24:], b.str("beta.1"))
	copy(npm[40:], b.str("build.5"))
	b.pkg("", bunResolutionRoot, nil, [2]uint32{bunBehaviorDev, 1}, [2]uint32{2, 2}, [2]uint32{2, 3}, [2]uint32{2, bunInvalidPackageID})
	b.pkg("a-long-library-name", bunResolutionGit, git)
	b.pkg("other", bunResolutionGit, unresolved, [2]uint32{2, 1})
	b.pkg("semver-tags", bunResolutionNpm, npm)
	want := []core.Dependency{
		// Reachable through the runtime dependency other, so not development.
		{Name: "a-long-library-name", DirectKnown: true, Scope: core.Runtime, Direct: true,
			Source: core.Source{Kind: core.SourceGit, Value: "https://git.example.com/team/lib.git", Ref: "0123456789abcdef0123456789abcdef01234567"}},
		{Name: "other", DirectKnown: true, Scope: core.Runtime, Direct: true, Source: core.Source{Kind: core.SourceGit, Value: "https://git.example.com/team/other.git", Ref: "main"}},
		{Name: "semver-tags", Version: "1.2.3-beta.1+build.5", DirectKnown: true, Scope: core.Runtime, Direct: true},
	}
	for _, fields := range []int{8, 7} {
		res, err := (&bunLockbParser{}).Parse("bun.lockb", b.bytes(fields))
		if err != nil {
			t.Fatalf("%d fields: %v", fields, err)
		}
		if !reflect.DeepEqual(res.Dependencies, want) {
			t.Errorf("%d fields: dependencies = %+v", fields, res.Dependencies)
		}
	}
}

func TestBunLockbInvalid(t *testing.T) {
	b := &bunTestLockb{}
	b.pkg("", bunResolutionRoot, nil)
	valid := b.bytes(8)
	wrongFormat := append([]byte(nil), valid...)
	wrongFormat[len(bunLockbHeader)] = 1
	wrongFields := append([]byte(nil), valid...)
	wrongFields[len(bunLockbHeader)+4+40+16] = 9
	// A second package reusing the root's dependency range.
	overlap := &bunTestLockb{}
	overlap.pkg("", bunResolutionRoot, nil, [2]uint32{2, 1}, [2]uint32{2, 1})
	overlap.pkg("shared", bunResolutionNpm, make([]byte, 56))
	copy(overlap.rows[1][80:96], overlap.rows[0][80:96])
	for name, content := range map[string][]byte{
		"overlapping ranges": overlap.bytes(8),
		"text lockfile":      []byte("{\n  \"lockfileVersion\": 1,\n}\n"),
		"format 1":           wrongFormat,
		"field count":        wrongFields,
		"truncated":          valid[:len(valid)-20],
		"header only":        []byte(bunLockbHeader),
	} {
		if _, err := (&bunLockbParser{}).Parse("bun.lockb", content); err == nil {
			t.Errorf("%s: expected an error", name)
		} else if !strings.Contains(err.Error(), "bun.lockb") {
			t.Errorf("%s: error %q does not name the file", name, err)
		}
	}
}
