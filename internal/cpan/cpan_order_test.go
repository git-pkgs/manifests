package cpan

import (
	"slices"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestModuleInSeveralSections(t *testing.T) {
	// Each module is missing from the sections before the one it should get its version from.
	tests := []struct {
		name    string
		parser  core.Parser
		content string
		want    []expectedDep
	}{
		{"Makefile.PL", &makefilePLParser{}, `
			TEST_REQUIRES => {'Z' => '4', 'C' => '4', 'B' => '4', 'A' => '4'},
			BUILD_REQUIRES => {'C' => '3', 'B' => '3', 'A' => '3'},
			CONFIGURE_REQUIRES => {'B' => '2', 'A' => '2'},
			PREREQ_PM => {'A' => '1'},`,
			[]expectedDep{{"A", "1", core.Runtime}, {"B", "2", core.Build}, {"C", "3", core.Build}, {"Z", "4", core.Test}}},
		{"Build.PL", &buildPLParser{}, `
			test_requires => {'Z' => '4', 'C' => '4', 'B' => '4', 'A' => '4'},
			build_requires => {'C' => '3', 'B' => '3', 'A' => '3'},
			configure_requires => {'B' => '2', 'A' => '2'},
			requires => {'A' => '1'},`,
			[]expectedDep{{"A", "1", core.Runtime}, {"B", "2", core.Build}, {"C", "3", core.Build}, {"Z", "4", core.Test}}},
		{"META.yml", &metaYMLParser{}, `
recommends: {Z: '5', D: '5', C: '5', B: '5', A: '5'}
test_requires: {D: '4', C: '4', B: '4', A: '4'}
build_requires: {C: '3', B: '3', A: '3'}
configure_requires: {B: '2', A: '2'}
requires: {A: '1'}
`,
			[]expectedDep{{"A", "1", core.Runtime}, {"B", "2", core.Build}, {"C", "3", core.Build}, {"D", "4", core.Test}, {"Z", "5", core.Optional}}},
		{"META.json phases", &metaJSONParser{}, `{"prereqs": {
			"x_other":   {"requires": {"Z": "6", "E": "6", "D": "6", "C": "6", "B": "6", "A": "6"}},
			"develop":   {"requires": {"E": "5", "D": "5", "C": "5", "B": "5", "A": "5"}},
			"test":      {"requires": {"D": "4", "C": "4", "B": "4", "A": "4"}},
			"build":     {"requires": {"C": "3", "B": "3", "A": "3"}},
			"configure": {"requires": {"B": "2", "A": "2"}},
			"runtime":   {"requires": {"A": "1"}}}}`,
			[]expectedDep{{"A", "1", core.Runtime}, {"B", "2", core.Build}, {"C", "3", core.Build}, {"D", "4", core.Test}, {"E", "5", core.Development}, {"Z", "6", core.Development}}},
		{"META.json relations", &metaJSONParser{}, `{"prereqs": {"runtime": {
			"x_z":        {"Z": "5"},
			"x_other":    {"Z": "4", "C": "4", "B": "4", "A": "4"},
			"suggests":   {"C": "3", "B": "3", "A": "3"},
			"recommends": {"B": "2", "A": "2"},
			"requires":   {"A": "1"}}}}`,
			[]expectedDep{{"A", "1", core.Runtime}, {"B", "2", core.Optional}, {"C", "3", core.Optional}, {"Z", "4", core.Optional}}},
		{"META.json conflicts", &metaJSONParser{}, `{"prereqs": {
			"runtime": {"conflicts": {"A": "< 2", "B": "< 2"}},
			"test":    {"requires": {"A": "2"}}}}`,
			[]expectedDep{{"A", "2", core.Test}}},
		{"META.json names", &metaJSONParser{}, `{"prereqs": {"test": {"requires": {"C": "1", "A": "1", "D": "1", "B": "1"}}}}`,
			[]expectedDep{{"A", "1", core.Test}, {"B", "1", core.Test}, {"C", "1", core.Test}, {"D", "1", core.Test}}},
		{"META.yml names", &metaYMLParser{}, `test_requires: {C: '1', A: '1', D: '1', B: '1'}`,
			[]expectedDep{{"A", "1", core.Test}, {"B", "1", core.Test}, {"C", "1", core.Test}, {"D", "1", core.Test}}},
		{"META.json unknown phases", &metaJSONParser{}, `{"prereqs": {
			"x_c": {"requires": {"C": "3", "B": "3", "A": "3"}},
			"x_b": {"requires": {"B": "2", "A": "2"}},
			"x_a": {"requires": {"A": "1"}}}}`,
			[]expectedDep{{"A", "1", core.Development}, {"B", "2", core.Development}, {"C", "3", core.Development}}},
		{"META.json required and recommended", &metaJSONParser{}, `{"prereqs": {
			"x_other":   {"requires": {"F": "9", "E": "9"}, "recommends": {"Z": "8", "F": "8"}},
			"build":     {"suggests": {"E": "7", "D": "7"}},
			"runtime":   {"suggests": {"D": "6", "C": "6", "B": "6"}, "recommends": {"C": "5", "B": "5", "A": "5"}},
			"develop":   {"requires": {"B": "4", "A": "4"}},
			"configure": {"requires": {"A": "3"}}}}`,
			[]expectedDep{{"A", "3", core.Build}, {"B", "4", core.Development}, {"C", "5", core.Optional}, {"D", "6", core.Optional}, {"E", "7", core.Build}, {"F", "9", core.Development}, {"Z", "8", core.Development}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 50 {
				res, err := tt.parser.Parse(tt.name, []byte(tt.content))
				if err != nil {
					t.Fatal(err)
				}
				var got []expectedDep
				for _, d := range res.Dependencies {
					got = append(got, expectedDep{d.Name, d.Version, d.Scope})
				}
				if !slices.Equal(got, tt.want) {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}
