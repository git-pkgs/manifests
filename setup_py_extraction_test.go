package manifests

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSetupPyExtractionStatus(t *testing.T) {
	for _, tc := range []struct {
		name, source    string
		want            ExtractionStatus
		deps, locations []string
	}{
		{"literal", "setup(name='app', install_requires=['requests>=2'], extras_require={'test': ['pytest']})", ExtractionComplete, []string{"pytest", "requests"}, nil},
		{"mixed", "setup(install_requires=['requests', *load(), build('not-a-dependency')], extras_require={'test': get_tests(), 'docs': ['sphinx']})", ExtractionPartial, []string{"requests", "sphinx"}, []string{"install_requires", "install_requires", "extras_require/test"}},
		{"unresolved only", "setup(name='app', install_requires=get_dependencies())", ExtractionPartial, nil, []string{"install_requires"}},
		{"explicit empty", "setup(name='app', install_requires=[], extras_require={})", ExtractionComplete, nil, nil},
		{"no dependency fields", "setup(name='app')", ExtractionComplete, nil, nil},
		{"computed kwargs", "setup(name='app', **config)", ExtractionPartial, nil, []string{"setup"}},
		{"concatenated list", "setup(install_requires=['requests'] + computed)", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"literal extras and unpacking", "setup(extras_require={'test': ['pytest'], **extra})", ExtractionPartial, []string{"pytest"}, []string{"extras_require"}},
		{"comment and string ignored", "# setup(install_requires=unknown)\nmessage = \"setup(install_requires=unknown)\"\nsetup(install_requires=['requests', # comment\n])", ExtractionComplete, []string{"requests"}, nil},
		{"known same-name fallback stays partial", "install_requires = ['requests']\nsetup(install_requires=install_requires)", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"sliced list keeps best-effort dependency", "setup(install_requires=['requests'][:0])", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"same-name extras fallback stays partial", "extras_require = {'test': ['pytest']}\nsetup(extras_require=extras_require)", ExtractionPartial, []string{"pytest"}, []string{"extras_require"}},
		{"unrelated setup receiver", "django.setup()\nsetup(install_requires=['requests'])", ExtractionComplete, []string{"requests"}, nil},
		{"conditional list", "setup(install_requires=['requests'] if PY3 else ['requests', 'six'])", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"same-name concatenation", "install_requires = ['requests']\nsetup(install_requires=install_requires + extra)", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"same-name function argument", "install_requires = ['requests']\nsetup(install_requires=sorted(install_requires))", ExtractionPartial, []string{"requests"}, []string{"install_requires"}},
		{"keyword arguments keep legacy result", "kwargs = dict(install_requires=['requests'])\nsetup(**kwargs)", ExtractionPartial, []string{"requests"}, []string{"setup"}},
		{"unicode and raw strings", "setup(install_requires=[u'requests', r'six'])", ExtractionComplete, []string{"requests", "six"}, nil},
		{"formatted and byte strings remain unresolved", "setup(install_requires=['requests', Fr'six{suffix}', b'wheel'])", ExtractionPartial, []string{"requests"}, []string{"install_requires", "install_requires"}},
		{"unsupported dependency fields", "setup(name='a', tests_require=['pytest'], setup_requires=compute())", ExtractionPartial, nil, []string{"tests_require", "setup_requires"}},
		{"unsupported field retains supported dependency", "setup(install_requires=['requests'], setup_requires=compute())", ExtractionPartial, []string{"requests"}, []string{"setup_requires"}},
		{"setuptools receiver", "setuptools.setup(install_requires=['requests'])", ExtractionComplete, []string{"requests"}, nil},
		{"distutils receiver", "distutils.core.setup(install_requires=['requests'])", ExtractionComplete, []string{"requests"}, nil},
		{"aliased setup preserves legacy result", "configure(install_requires=['requests'])", ExtractionUnspecified, []string{"requests"}, nil},
		{"unrecognized setup call", "configure(install_requires=get_dependencies())", ExtractionUnspecified, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := parsePython(t, "setup.py", tc.source)
			if result.ExtractionStatus != tc.want {
				t.Fatalf("extraction status = %q, want %q", result.ExtractionStatus, tc.want)
			}
			var names []string
			for _, dep := range result.Dependencies {
				if dep.Name == "pytest" && dep.Scope != Test {
					t.Fatalf("pytest scope = %q, want %q", dep.Scope, Test)
				}
				names = append(names, dep.Name)
			}
			slices.Sort(names)
			if !slices.Equal(names, tc.deps) {
				t.Fatalf("dependencies = %v, want %v", names, tc.deps)
			}
			var locations []string
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Message == "" {
					t.Fatal("diagnostic lacks a message")
				}
				locations = append(locations, diagnostic.Location)
			}
			if !slices.Equal(locations, tc.locations) {
				t.Fatalf("diagnostic locations = %v, want %v", locations, tc.locations)
			}
		})
	}
}

func TestExtractionStatusOmittedForUnchangedParsers(t *testing.T) {
	result := parsePython(t, "requirements.txt", "requests==2.32.0\n")
	if result.ExtractionStatus != ExtractionUnspecified {
		t.Fatalf("unexpected status: %q", result.ExtractionStatus)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ExtractionStatus") {
		t.Fatalf("default status should not change JSON output: %s", data)
	}
}
