package pypi

import (
	"net/url"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("pypi", core.Manifest, &pantsParser{}, core.ExactMatch("pants.toml"))
}

type pantsParser struct{}

func (p *pantsParser) Parse(filename string, content []byte) (*core.Result, error) {
	var config map[string]any
	if err := toml.Unmarshal(content, &config); err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	global, _ := config["GLOBAL"].(map[string]any)
	result := &core.Result{}
	if version, ok := global["pants_version"].(string); ok {
		result.Requirements = []core.Requirement{{Kind: core.RequirementToolchain, Name: "pants", Constraint: version}}
	}

	// backend_packages names Python modules, including built-in and local
	// backends. Only plugins and plugins.add declare packages to install.
	location := "GLOBAL/plugins"
	plugins := global["plugins"]
	if changes, ok := plugins.(map[string]any); ok {
		plugins = changes["add"]
		location += "/add"
	}
	locations := make(map[string]int)
	entries, _ := plugins.([]any)
	for _, entry := range entries {
		text, _ := entry.(string)
		req, ok := parsePEP508Requirement(text)
		if !ok {
			continue
		}
		appendPEP508(&result.Dependencies, &result.Declarations, locations, location, req, core.Build)
		if req.URL != "" {
			source := pantsPluginSource(req.URL)
			dep := &result.Dependencies[len(result.Dependencies)-1]
			dec := &result.Declarations[len(result.Declarations)-1]
			dep.Source, dep.NoPURL = source, true
			dec.Source, dec.NoPURL = source, true
		}
	}
	return result, nil
}

func pantsPluginSource(raw string) core.Source {
	if strings.HasPrefix(raw, "git+") {
		return core.Source{Kind: core.SourceGit, Value: raw}
	}
	if u, err := url.Parse(raw); err == nil {
		switch u.Scheme {
		case "file":
			if u.Host == "" && u.Path != "" {
				raw = u.Path
			}
			return core.Source{Kind: core.SourcePath, Value: raw}
		case "":
			return core.Source{Kind: core.SourcePath, Value: raw}
		}
	}
	return core.Source{Kind: core.SourceURL, Value: raw}
}
