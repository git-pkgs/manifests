package pypi

import (
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// Limit work across all groups, including repeated file references.
const maxDynamicFiles = 64
const maxDynamicBytes = 4 << 20

func dynamicFiles(filename, root string, fields []string, dynamic map[string]any, deps *[]core.Dependency, declarations *[]core.Declaration, locations map[string]int) []string {
	if !slices.Contains(fields, "dependencies") && !slices.Contains(fields, "optional-dependencies") {
		return nil
	}
	var repo *os.Root
	if root != "" {
		var err error
		repo, err = os.OpenRoot(root)
		if err != nil {
			return []string{"setuptools: repository unavailable"}
		}
		defer func() { _ = repo.Close() }()
	}
	var diagnostics []string
	remaining := int64(maxDynamicBytes)
	count := 0
	read := func(spec any, prefix string, scope core.Scope) {
		table, _ := spec.(map[string]any)
		files, _ := table["file"].([]any)
		if single, ok := table["file"].(string); ok {
			files = []any{single}
		}
		if len(files) == 0 {
			diagnostics = append(diagnostics, prefix+": no file declaration")
			return
		}
		for _, item := range files {
			count++
			if count > maxDynamicFiles {
				if count == maxDynamicFiles+1 {
					diagnostics = append(diagnostics, "setuptools: too many files")
				}
				return
			}
			file, _ := item.(string)
			location := prefix + "/" + url.PathEscape(file)
			if repo == nil {
				diagnostics = append(diagnostics, location+": repository access unavailable")
				continue
			}
			data, ok := readDynamicFile(repo, filename, file, remaining)
			remaining -= int64(len(data))
			if !ok {
				diagnostics = append(diagnostics, location+": cannot read bounded repository file")
				continue
			}
			for line := range strings.SplitSeq(string(data), "\n") {
				text := requirementsLine(line)
				if text == "" {
					continue
				}
				req, ok := parsePEP508Requirement(text)
				if !ok || strings.HasPrefix(text, "-") {
					diagnostics = append(diagnostics, location+": unsupported requirement")
					continue
				}
				appendPEP508(deps, declarations, locations, location, req, scope)
			}
		}
	}
	if slices.Contains(fields, "dependencies") {
		read(dynamic["dependencies"], "tool/setuptools/dynamic/dependencies", core.Runtime)
	}
	if slices.Contains(fields, "optional-dependencies") {
		groups, _ := dynamic["optional-dependencies"].(map[string]any)
		if len(groups) == 0 {
			diagnostics = append(diagnostics, "setuptools: no optional dependency groups")
		}
		for _, group := range sortedStringKeys(groups) {
			read(groups[group], "tool/setuptools/dynamic/optional-dependencies/"+url.PathEscape(group), optionalGroupScope(group))
		}
	}
	return diagnostics
}

func readDynamicFile(repo *os.Root, filename, file string, remaining int64) ([]byte, bool) {
	if remaining <= 0 || file == "" || path.IsAbs(file) || strings.ContainsAny(filename+file, ":\\") {
		return nil, false
	}
	name := path.Join(path.Dir(filename), file)
	if !fs.ValidPath(name) || !fs.ValidPath(path.Clean(filename)) {
		return nil, false
	}
	info, err := repo.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
		return nil, false
	}
	f, err := repo.Open(name)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, remaining+1))
	return data, err == nil && int64(len(data)) <= remaining
}
