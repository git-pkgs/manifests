package pypi

import (
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// Limit work across all groups, including repeated file references.
const maxDynamicFiles = 64
const maxDynamicBytes = 4 << 20

func dynamicFiles(filename, root string, fields []string, dynamic map[string]any, deps *[]core.Dependency, declarations *[]core.Declaration, locations map[string]int) []core.Diagnostic {
	runtime := dynamic["dependencies"] != nil && slices.Contains(fields, "dependencies")
	optional := dynamic["optional-dependencies"] != nil && slices.Contains(fields, "optional-dependencies")
	if !runtime && !optional {
		return nil
	}
	var diagnostics []core.Diagnostic
	report := func(location, message string) {
		diagnostics = append(diagnostics, core.Diagnostic{Location: location, Message: message})
	}
	var repo *os.Root
	if root != "" {
		var err error
		repo, err = os.OpenRoot(root)
		if err != nil {
			report("setuptools", "repository unavailable")
			return diagnostics
		}
		defer func() { _ = repo.Close() }()
		base, err := filepath.Abs(root)
		if err != nil {
			report("setuptools", "repository unavailable")
			return diagnostics
		}
		absolute, err := filepath.Abs(filename)
		if err != nil {
			report("setuptools", "invalid manifest path")
			return diagnostics
		}
		filename, err = filepath.Rel(base, absolute)
		if err != nil || !filepath.IsLocal(filename) {
			report("setuptools", "manifest outside repository")
			return diagnostics
		}
	}
	remaining := int64(maxDynamicBytes)
	count := 0
	read := func(spec any, prefix string, scope core.Scope) {
		table, _ := spec.(map[string]any)
		files, _ := table["file"].([]any)
		if single, ok := table["file"].(string); ok {
			files = []any{single}
		}
		if len(files) == 0 {
			report(prefix, "no file declaration")
			return
		}
		for _, item := range files {
			count++
			if count > maxDynamicFiles {
				if count == maxDynamicFiles+1 {
					report("setuptools", "too many files")
				}
				return
			}
			file, _ := item.(string)
			location := prefix + "/" + url.PathEscape(file)
			if repo == nil {
				report(location, "repository access unavailable")
				continue
			}
			data, message := readDynamicFile(repo, filename, file, remaining)
			remaining -= int64(len(data))
			if message != "" {
				report(location, message)
				continue
			}
			invalid := false
			for line := range strings.SplitSeq(string(data), "\n") {
				text := requirementsLine(line)
				if text == "" {
					continue
				}
				req, ok := parsePEP508Requirement(text)
				if !ok || strings.HasPrefix(text, "-") {
					invalid = true
					continue
				}
				appendPEP508(deps, declarations, locations, location, req, scope)
			}
			if invalid {
				report(location, "unsupported requirement")
			}
		}
	}
	if runtime {
		read(dynamic["dependencies"], "tool/setuptools/dynamic/dependencies", core.Runtime)
	}
	if optional {
		groups, _ := dynamic["optional-dependencies"].(map[string]any)
		if len(groups) == 0 {
			report("setuptools", "no optional dependency groups")
		}
		for _, group := range sortedStringKeys(groups) {
			read(groups[group], "tool/setuptools/dynamic/optional-dependencies/"+url.PathEscape(group), optionalGroupScope(group))
		}
	}
	return diagnostics
}

func readDynamicFile(repo *os.Root, filename, file string, remaining int64) ([]byte, string) {
	if file == "" {
		return nil, "empty filename"
	}
	// On Windows, filepath.IsAbs needs a volume name, so it takes "/file" and "\file" for relative.
	if file[0] == '/' || file[0] == '\\' || filepath.IsAbs(file) || filepath.VolumeName(file) != "" {
		return nil, "outside repository"
	}
	name := filepath.Join(filepath.Dir(filename), file)
	if !filepath.IsLocal(name) {
		return nil, "outside repository"
	}
	info, err := repo.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "file absent"
	}
	if errors.Is(err, fs.ErrPermission) {
		return nil, "permission denied"
	}
	if err != nil {
		return nil, "path inaccessible or outside repository"
	}
	if !info.Mode().IsRegular() {
		return nil, "not a regular file"
	}
	if remaining <= 0 || info.Size() > remaining {
		return nil, "byte limit reached"
	}
	f, err := repo.Open(name)
	if err != nil {
		return nil, "cannot open file"
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, remaining+1))
	if err != nil {
		return data, "cannot read file"
	}
	if int64(len(data)) > remaining {
		return data, "byte limit reached"
	}
	return data, ""
}
