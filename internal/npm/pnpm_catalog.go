package npm

import (
	"net/url"

	"github.com/git-pkgs/manifests/internal/core"
	"go.yaml.in/yaml/v3"
)

// collectPnpmCatalogs records every named catalog under the catalogs key.
func collectPnpmCatalogs(declarations *[]core.Declaration, locations map[string]int, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if key := node.Content[index]; key.Kind == yaml.ScalarNode && key.Value != "" {
			collectPnpmCatalog(declarations, locations, "catalogs/"+url.PathEscape(key.Value), node.Content[index+1])
		}
	}
}

// collectPnpmCatalog records the version ranges of one catalog as declarations.
func collectPnpmCatalog(declarations *[]core.Declaration, locations map[string]int, prefix string, node *yaml.Node) {
	for _, member := range yamlStringMembers(node) {
		if member.key == "" {
			continue
		}
		name, version := parseNpmAlias(member.key, member.value)
		*declarations = append(*declarations, core.Declaration{
			Name:     name,
			Version:  version,
			Scope:    core.Runtime,
			Direct:   true,
			Location: core.NextLocation(locations, prefix+"/"+url.PathEscape(member.key)),
		})
	}
}
