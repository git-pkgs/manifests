package rebar

import (
	"os"
	"reflect"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestAppSrc(t *testing.T) {
	content, err := os.ReadFile("../../testdata/rebar/myapp.app.src")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}
	res, err := (&appSrcParser{}).Parse("myapp.app.src", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if res.Name != "myapp" || res.Version != "0.3.1" {
		t.Errorf("package = %q %q", res.Name, res.Version)
	}
	if !reflect.DeepEqual(res.Licenses, []string{"Apache-2.0", "MIT"}) {
		t.Errorf("licenses = %v", res.Licenses)
	}
	if res.Metadata.Description == nil || *res.Metadata.Description != "An example OTP application" {
		t.Errorf("description = %v", res.Metadata.Description)
	}
	wantLinks := []core.Link{
		{Label: "GitHub", URL: "https://github.com/example/myapp"},
		{Label: "Changelog", URL: "https://github.com/example/myapp/blob/main/CHANGELOG.md"},
	}
	if !reflect.DeepEqual(res.Metadata.Links, wantLinks) {
		t.Errorf("links = %+v", res.Metadata.Links)
	}

	want := []core.Dependency{
		{Name: "cowboy", Scope: core.Runtime, Direct: true},
		{Name: "jsx", Scope: core.Runtime, Direct: true},
		{Name: "telemetry", Scope: core.Optional, Direct: true},
		{Name: "worker_pool", Scope: core.Runtime, Direct: true},
	}
	if !reflect.DeepEqual(res.Dependencies, want) {
		t.Errorf("dependencies = %+v", res.Dependencies)
	}
	var locations []string
	for _, declaration := range res.Declarations {
		locations = append(locations, declaration.Location)
	}
	wantLocations := []string{"applications/cowboy", "applications/jsx", "applications/telemetry", "included_applications/worker_pool"}
	if !reflect.DeepEqual(locations, wantLocations) {
		t.Errorf("locations = %v", locations)
	}
}

func TestAppSrcEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		content string
		app     string
		version string
		deps    int
	}{
		{"git version", `{application, a, [{vsn, "git"}, {applications, [kernel, stdlib, logger, elixir]}]}.`, "a", "", 0},
		{"command version", `{application, b, [{vsn, {cmd, "echo 1"}}, {applications, [dep]}]}.`, "b", "", 1},
		{"only optional", `{application, c, [{optional_applications, [opt]}]}.`, "c", "", 1},
		{"not an application", `{other, d, []}.`, "", "", 0},
		{"empty", "% nothing here\n", "", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := (&appSrcParser{}).Parse("x.app.src", []byte(tt.content))
			if err != nil {
				t.Fatal(err)
			}
			if res.Name != tt.app || res.Version != tt.version || len(res.Dependencies) != tt.deps {
				t.Errorf("result = %q %q %+v", res.Name, res.Version, res.Dependencies)
			}
		})
	}
}

func TestAppSrcInvalid(t *testing.T) {
	if _, err := (&appSrcParser{}).Parse("x.app.src", []byte("{application, a, [")); err == nil {
		t.Error("expected a parse error")
	}
}
