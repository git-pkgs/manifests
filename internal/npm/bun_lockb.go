package npm

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("npm", core.Lockfile, &bunLockbParser{}, core.ExactMatch("bun.lockb"))
}

// bunLockbParser reads the binary lockfile Bun wrote before bun.lock.
type bunLockbParser struct{}

const (
	bunLockbHeader = "#!/usr/bin/env bun\nbun-lockfile-format-v0\n"
	// Format 2 is the only one Bun 1.x reads.
	bunLockbFormat = 2

	bunResolutionRoot          = 1
	bunResolutionNpm           = 2
	bunResolutionGithub        = 16
	bunResolutionGit           = 32
	bunResolutionWorkspace     = 72
	bunResolutionRemoteTarball = 80

	bunBehaviorOptional = 1 << 2
	bunBehaviorDev      = 1 << 3

	bunInvalidPackageID = ^uint32(0)
	bunDependencySize   = 26
)

// bunPackageColumns are the byte sizes of the package fields, stored column by column.
// The last column, scripts, is absent in lockfiles from before Bun 0.6.8.
var bunPackageColumns = []int{
	8,  // name
	8,  // name_hash
	64, // resolution
	8,  // dependencies
	8,  // resolutions
	88, // meta
	20, // bin
	49, // scripts
}

var errBunLockbTruncated = errors.New("truncated bun.lockb")

func (p *bunLockbParser) Parse(filename string, content []byte) (*core.Result, error) {
	lockfile, err := readBunLockb(content)
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	return &core.Result{Dependencies: lockfile.packageDependencies()}, nil
}

// bunLockb holds the parts of a bun.lockb needed to list packages.
type bunLockb struct {
	packages     []bunLockbPackage
	resolutions  []byte
	dependencies []byte
	strings      []byte
}

// bunLockbPackage is one row of the package table.
type bunLockbPackage struct {
	name, resolution, dependencies, resolutions, meta []byte
}

// bunLockbReader reads little-endian values and bounds-checks every access.
type bunLockbReader struct {
	data []byte
	pos  int
}

func (r *bunLockbReader) bytes(n int) ([]byte, error) {
	if n < 0 || r.pos+n > len(r.data) {
		return nil, errBunLockbTruncated
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *bunLockbReader) u32() (uint32, error) {
	b, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (r *bunLockbReader) u64() (uint64, error) {
	b, err := r.bytes(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b), nil
}

// span reads a [start, end) offset pair and returns the bytes it covers.
func (r *bunLockbReader) span() ([]byte, uint64, error) {
	start, err := r.u64()
	if err != nil {
		return nil, 0, err
	}
	end, err := r.u64()
	if err != nil {
		return nil, 0, err
	}
	if start > end || end > uint64(len(r.data)) {
		return nil, 0, errBunLockbTruncated
	}
	return r.data[start:end], end, nil
}

func readBunLockb(content []byte) (*bunLockb, error) {
	if !bytes.HasPrefix(content, []byte(bunLockbHeader)) {
		return nil, errors.New("missing bun.lockb header")
	}
	r := &bunLockbReader{data: content, pos: len(bunLockbHeader)}
	format, err := r.u32()
	if err != nil {
		return nil, err
	}
	if format != bunLockbFormat {
		return nil, fmt.Errorf("unsupported bun.lockb format %d", format)
	}
	// Skip the 32 byte meta hash and the total size.
	if _, err := r.bytes(32 + 8); err != nil {
		return nil, err
	}

	lockfile := &bunLockb{}
	end, err := lockfile.readPackages(r)
	if err != nil {
		return nil, err
	}

	// Buffers follow in order: trees, hoisted_dependencies, resolutions, dependencies, extern_strings, string_bytes.
	r.pos = int(end)
	buffers := make([][]byte, 6)
	for i := range buffers {
		data, next, err := r.span()
		if err != nil {
			return nil, err
		}
		buffers[i] = data
		r.pos = int(next)
	}
	lockfile.resolutions, lockfile.dependencies, lockfile.strings = buffers[2], buffers[3], buffers[5]
	return lockfile, nil
}

// readPackages reads the package table and returns the offset where it ends.
func (l *bunLockb) readPackages(r *bunLockbReader) (uint64, error) {
	count, err := r.u64()
	if err != nil {
		return 0, err
	}
	if _, err := r.u64(); err != nil { // alignment
		return 0, err
	}
	fields, err := r.u64()
	if err != nil {
		return 0, err
	}
	if fields != uint64(len(bunPackageColumns)) && fields != uint64(len(bunPackageColumns)-1) {
		return 0, fmt.Errorf("unexpected bun.lockb package field count %d", fields)
	}
	table, end, err := r.span()
	if err != nil {
		return 0, err
	}
	rowSize := 0
	for _, size := range bunPackageColumns[:fields] {
		rowSize += size
	}
	if count > uint64(len(table)/rowSize) || uint64(len(table)) != count*uint64(rowSize) {
		return 0, errBunLockbTruncated
	}
	n := int(count)
	column := func(index int) []byte {
		offset := 0
		for _, size := range bunPackageColumns[:index] {
			offset += size * n
		}
		return table[offset : offset+bunPackageColumns[index]*n]
	}
	names, resolutions, deps, resolved, metas := column(0), column(2), column(3), column(4), column(5)
	l.packages = make([]bunLockbPackage, n)
	for i := range l.packages {
		l.packages[i] = bunLockbPackage{
			name:         names[i*8 : i*8+8],
			resolution:   resolutions[i*64 : i*64+64],
			dependencies: deps[i*8 : i*8+8],
			resolutions:  resolved[i*8 : i*8+8],
			meta:         metas[i*88 : i*88+88],
		}
	}
	return end, nil
}

// str decodes a Bun semver String: up to 8 bytes inline, or an offset and length into string_bytes.
func (l *bunLockb) str(s []byte) string {
	if s[7]&0x80 == 0 {
		if i := bytes.IndexByte(s, 0); i >= 0 {
			return string(s[:i])
		}
		return string(s)
	}
	off := binary.LittleEndian.Uint32(s[0:4])
	length := binary.LittleEndian.Uint32(s[4:8]) &^ (1 << 31)
	if uint64(off)+uint64(length) > uint64(len(l.strings)) {
		return ""
	}
	return string(l.strings[off : off+length])
}

// bunEdge is a dependency of a package and the package it resolved to.
type bunEdge struct {
	behavior byte
	target   uint32
}

// edges returns the dependencies of package id with their resolved package ids.
func (l *bunLockb) edges(id int) []bunEdge {
	pkg := l.packages[id]
	off := binary.LittleEndian.Uint32(pkg.dependencies[0:4])
	length := binary.LittleEndian.Uint32(pkg.dependencies[4:8])
	resOff := binary.LittleEndian.Uint32(pkg.resolutions[0:4])
	var edges []bunEdge
	for i := uint32(0); i < length; i++ {
		depAt := uint64(off+i) * bunDependencySize
		resAt := uint64(resOff+i) * 4
		if depAt+bunDependencySize > uint64(len(l.dependencies)) || resAt+4 > uint64(len(l.resolutions)) {
			break
		}
		target := binary.LittleEndian.Uint32(l.resolutions[resAt:])
		if target == bunInvalidPackageID || int(target) >= len(l.packages) {
			continue
		}
		edges = append(edges, bunEdge{behavior: l.dependencies[depAt+16], target: target})
	}
	return edges
}

// isBunRoot reports whether a package is the root or a workspace member.
func isBunRoot(pkg bunLockbPackage) bool {
	return pkg.resolution[0] == bunResolutionRoot || pkg.resolution[0] == bunResolutionWorkspace
}

// scopes gives each package the best scope any path from a root allows: runtime, optional, then development.
func (l *bunLockb) scopes() ([]core.Scope, []bool) {
	scopes := make([]core.Scope, len(l.packages))
	direct := make([]bool, len(l.packages))
	for id, pkg := range l.packages {
		if !isBunRoot(pkg) {
			continue
		}
		for _, edge := range l.edges(id) {
			direct[edge.target] = true
		}
	}
	for _, scope := range []core.Scope{core.Runtime, core.Optional, core.Development} {
		var queue []int
		for id, pkg := range l.packages {
			if isBunRoot(pkg) {
				queue = append(queue, id)
			}
		}
		visited := make([]bool, len(l.packages))
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if visited[id] {
				continue
			}
			visited[id] = true
			if scopes[id] == "" {
				scopes[id] = scope
			}
			for _, edge := range l.edges(id) {
				if bunEdgeScopeAllowed(edge.behavior, scope) {
					queue = append(queue, int(edge.target))
				}
			}
		}
	}
	return scopes, direct
}

// bunEdgeScopeAllowed reports whether an edge may be followed while assigning scope.
func bunEdgeScopeAllowed(behavior byte, scope core.Scope) bool {
	switch {
	case behavior&bunBehaviorDev != 0:
		return scope == core.Development
	case behavior&bunBehaviorOptional != 0:
		return scope != core.Runtime
	}
	return true
}

func (l *bunLockb) packageDependencies() []core.Dependency {
	scopes, direct := l.scopes()
	var deps []core.Dependency
	for id, pkg := range l.packages {
		dep, ok := l.dependency(pkg)
		if !ok {
			continue
		}
		dep.Scope = scopes[id]
		if dep.Scope == "" {
			dep.Scope = core.Runtime
		}
		dep.Direct = direct[id]
		deps = append(deps, dep)
	}
	return deps
}

// dependency builds a dependency from a package row, skipping the root, workspaces and local packages.
func (l *bunLockb) dependency(pkg bunLockbPackage) (core.Dependency, bool) {
	dep := core.Dependency{Name: l.str(pkg.name)}
	value := pkg.resolution[8:]
	switch pkg.resolution[0] {
	case bunResolutionNpm:
		dep.RegistryURL = l.str(value[0:8])
		dep.Version = l.bunVersion(value[8:56])
		dep.Integrity = bunIntegrity(pkg.meta[20:85])
	case bunResolutionGithub:
		dep.Source = core.Source{Kind: core.SourceGitHub, Value: l.str(value[0:8]) + "/" + l.str(value[8:16]), Ref: l.bunCommit(value)}
	case bunResolutionGit:
		dep.Source = core.Source{Kind: core.SourceGit, Value: l.str(value[8:16]), Ref: l.bunCommit(value)}
	case bunResolutionRemoteTarball:
		dep.Source = core.Source{Kind: core.SourceURL, Value: l.str(value[0:8])}
	default:
		return dep, false
	}
	return dep, dep.Name != ""
}

// bunCommit returns the resolved commit of a repository, or the committish when unresolved.
func (l *bunLockb) bunCommit(repository []byte) string {
	resolved := l.str(repository[24:32])
	if resolved == "" {
		return l.str(repository[16:24])
	}
	// Tarball-style names such as owner-repo-sha keep the sha last.
	if i := strings.LastIndexByte(resolved, '-'); i >= 0 {
		return resolved[i+1:]
	}
	return resolved
}

// bunVersion formats a semver Version: major, minor and patch, then the pre and build tags.
func (l *bunLockb) bunVersion(v []byte) string {
	version := strconv.FormatUint(uint64(binary.LittleEndian.Uint32(v[0:4])), 10) + "." +
		strconv.FormatUint(uint64(binary.LittleEndian.Uint32(v[4:8])), 10) + "." +
		strconv.FormatUint(uint64(binary.LittleEndian.Uint32(v[8:12])), 10)
	if pre := l.str(v[16:24]); pre != "" {
		version += "-" + pre
	}
	if build := l.str(v[32:40]); build != "" {
		version += "+" + build
	}
	return version
}

// bunIntegrity renders the stored digest as a Subresource Integrity string.
func bunIntegrity(integrity []byte) string {
	algorithms := map[byte]struct {
		name string
		size int
	}{1: {"sha1", 20}, 2: {"sha256", 32}, 3: {"sha384", 48}, 4: {"sha512", 64}}
	algorithm, ok := algorithms[integrity[0]]
	if !ok {
		return ""
	}
	return algorithm.name + "-" + base64.StdEncoding.EncodeToString(integrity[1:1+algorithm.size])
}
