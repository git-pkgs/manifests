package manifests

import (
	"fmt"
	"path"
	"strings"

	"github.com/git-pkgs/manifests/internal/core"
)

// includingFile is a discovered manifest whose includes are still to be
// followed.
type includingFile struct {
	path      string
	ecosystem string
	parser    core.IncludeParser
	content   []byte
}

// discoverIncludes adds the files that the manifests discovered so far
// include, such as the -r and -c files of a requirements.txt, and the files
// those include in turn. Each file is read once, so cycles end.
func (d *manifestDiscovery) discoverIncludes() {
	var queue []includingFile
	read := make(map[string]bool)
	enqueue := func(file includingFile) error {
		if read[file.path] {
			return nil
		}
		content, err := d.reader.ReadFile(file.path)
		if err != nil {
			return err
		}
		read[file.path] = true
		file.content = content
		queue = append(queue, file)
		return nil
	}

	for _, item := range d.sorted() {
		parser, ecosystem, _ := core.IdentifyParser(item.Path)
		includes, ok := parser.(core.IncludeParser)
		if !ok {
			continue
		}
		if err := enqueue(includingFile{path: item.Path, ecosystem: ecosystem, parser: includes}); err != nil {
			d.warn(fmt.Errorf("reading %s for included files: %w", item.Path, err))
		}
	}

	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		for _, include := range file.parser.Includes(file.content) {
			target, ok := resolveIncludePath(file.path, include.Path)
			if !ok {
				d.warn(fmt.Errorf("%s: included file %q is outside the repository", file.path, include.Path))
				continue
			}
			err := enqueue(includingFile{path: target, ecosystem: file.ecosystem, parser: file.parser})
			if err != nil {
				d.warn(fmt.Errorf("%s: reading included file %q: %w", file.path, include.Path, err))
				continue
			}
			d.addInclude(target, file, include)
		}
	}
}

// addInclude records an included file. An entry discovered by name is kept as
// it is.
func (d *manifestDiscovery) addInclude(target string, file includingFile, include Include) {
	kind := Manifest
	if include.Constraint {
		kind = Supplement
	}
	key := discoveredManifestKey{path: target, ecosystem: file.ecosystem, kind: kind}
	if _, exists := d.items[key]; exists {
		return
	}
	d.items[key] = DiscoveredManifest{
		Path:       target,
		Ecosystem:  file.ecosystem,
		Kind:       kind,
		IncludedBy: file.path,
	}
}

// resolveIncludePath resolves an include relative to the file that names it.
// It reports false for URLs and for paths outside the repository.
func resolveIncludePath(from, target string) (string, bool) {
	if scheme, _, ok := strings.Cut(target, ":"); ok {
		switch strings.ToLower(scheme) {
		case "http", "https", "file":
			return "", false
		}
	}
	return resolveRepositoryPath(path.Dir(from), target)
}
