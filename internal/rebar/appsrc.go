package rebar

import (
	"github.com/git-pkgs/manifests/internal/core"
)

func init() {
	core.Register("hex", core.Manifest, &appSrcParser{}, core.SuffixMatch(".app.src"))
}

// appSrcParser parses OTP application resource files (*.app.src).
type appSrcParser struct{}

// otpApplications ships with Erlang/OTP or Elixir, so it is not a package.
var otpApplications = map[string]bool{
	"asn1": true, "common_test": true, "compiler": true, "crypto": true, "debugger": true,
	"dialyzer": true, "diameter": true, "edoc": true, "eldap": true, "erl_docgen": true,
	"erl_interface": true, "erts": true, "et": true, "eunit": true, "ftp": true,
	"hipe": true, "inets": true, "jinterface": true, "kernel": true, "megaco": true,
	"mnesia": true, "observer": true, "odbc": true, "os_mon": true, "otp_mibs": true,
	"parsetools": true, "public_key": true, "reltool": true, "runtime_tools": true,
	"sasl": true, "snmp": true, "ssh": true, "ssl": true, "stdlib": true,
	"syntax_tools": true, "tftp": true, "tools": true, "wx": true, "xmerl": true,
	"elixir": true, "eex": true, "ex_unit": true, "iex": true, "logger": true, "mix": true,
}

func (p *appSrcParser) Parse(filename string, content []byte) (*core.Result, error) {
	terms, err := parseErlangTerms(string(content))
	if err != nil {
		return nil, &core.ParseError{Filename: filename, Err: err}
	}
	result := &core.Result{}
	if len(terms) == 0 {
		return result, nil
	}
	application, ok := terms[0].tagged("application")
	if !ok || len(application) != 2 || application[0].kind != termAtom {
		return result, nil
	}
	result.Name = application[0].value
	properties := application[1]

	if vsn, ok := property(properties, "vsn"); ok && vsn.kind == termString && vsn.value != "git" {
		result.Version = vsn.value
	}
	if description, ok := property(properties, "description"); ok && description.kind == termString {
		value := description.value
		result.Metadata.Description = &value
	}
	if licenses, ok := property(properties, "licenses"); ok {
		for _, license := range licenses.items {
			if license.kind == termString && license.value != "" {
				result.Licenses = append(result.Licenses, license.value)
			}
		}
	}
	if links, ok := property(properties, "links"); ok {
		for _, link := range links.items {
			if link.kind == termTuple && len(link.items) == 2 && link.items[0].kind == termString && link.items[1].kind == termString {
				result.Metadata.Links = append(result.Metadata.Links, core.Link{Label: link.items[0].value, URL: link.items[1].value})
			}
		}
	}

	// OTP 24 requires optional applications to also be listed in applications.
	optional := make(map[string]bool)
	if list, ok := property(properties, "optional_applications"); ok {
		for _, app := range list.items {
			if app.kind == termAtom {
				optional[app.value] = true
			}
		}
	}
	locations := make(map[string]int)
	seen := make(map[string]bool)
	for _, field := range []string{"applications", "included_applications", "optional_applications"} {
		list, ok := property(properties, field)
		if !ok {
			continue
		}
		for _, app := range list.items {
			if app.kind != termAtom || otpApplications[app.value] || seen[app.value] {
				continue
			}
			seen[app.value] = true
			scope := core.Runtime
			if optional[app.value] {
				scope = core.Optional
			}
			result.Dependencies = append(result.Dependencies, core.Dependency{Name: app.value, Scope: scope, Direct: true})
			result.Declarations = append(result.Declarations, core.Declaration{
				Name:     app.value,
				Scope:    scope,
				Direct:   true,
				Location: core.NextLocation(locations, field+"/"+app.value),
			})
		}
	}
	return result, nil
}
