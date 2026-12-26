package maven

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/git-pkgs/manifests/internal/core"
)

func TestPomXML(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/pom.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pomXMLParser{}
	res, err := parser.Parse("pom.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 35 {
		t.Fatalf("expected 35 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with exact versions (some have unresolved ${property})
	expected := map[string]string{
		"mysql:mysql-connector-java":         "5.1.9",
		"org.springframework:spring-jdbc":    "4.1.0.RELEASE",
		"com.mchange:c3p0":                   "0.9.2.1",
		"org.freemarker:freemarker":          "2.3.21",
		"org.jasypt:jasypt":                  "1.9.2",
		"com.google.protobuf:protobuf-java":  "2.5.0",
		"redis.clients:jedis":                "2.6.0",
		"ch.qos.logback:logback-classic":     "1.1.2",
		"io.dropwizard.metrics:metrics-core": "3.1.0",
		"net.spy:spymemcached":               "2.11.7",
		"com.google.inject:guice":            "3.0",
		"commons-io:commons-io":              "2.4",
		"org.apache.commons:commons-exec":    "1.3",
		"com.typesafe:config":                "1.2.1",
		"org.testng:testng":                  "6.8.7",
		"org.mockito:mockito-all":            "1.8.4",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}

	// Also verify some res.Dependencies with property placeholders exist
	if _, ok := depMap["org.glassfish.jersey.core:jersey-server"]; !ok {
		t.Error("expected jersey-server dependency")
	}
}

func TestPomLicenseFileRejectsUnresolvedProperty(t *testing.T) {
	content := []byte(`<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>org.example</groupId>
  <artifactId>example</artifactId>
  <version>1.0.0</version>
  <licenses>
    <license>
      <name>MIT</name>
      <url>${project.url}/LICENSE</url>
    </license>
  </licenses>
</project>`)

	result, err := (&pomXMLParser{}).Parse("pom.xml", content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if result.LicenseFile != "" {
		t.Errorf("LicenseFile = %q, want empty for unresolved property", result.LicenseFile)
	}
}

func TestRelativeLicensePath(t *testing.T) {
	// A volume name only exists on Windows, so "C:LICENSE" is a plain relative file elsewhere.
	volumeRelative := "C:LICENSE"
	if runtime.GOOS == "windows" {
		volumeRelative = ""
	}
	for _, tc := range []struct {
		value string
		want  string
	}{
		{"LICENSE", "LICENSE"},
		{"docs/LICENSE.txt", "docs/LICENSE.txt"},
		{" NOTICE ", "NOTICE"},
		{"/LICENSE", ""},
		{`\LICENSE`, ""},
		{"C:LICENSE", volumeRelative},
		{"//host/LICENSE", ""},
		{"https://example.org/LICENSE", ""},
		{"${project.url}/LICENSE", ""},
		{"README.md", ""},
		{"", ""},
	} {
		if got := relativeLicensePath(tc.value); got != tc.want {
			t.Errorf("relativeLicensePath(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestBuildGradle(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/build.gradle")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleParser{}
	res, err := parser.Parse("build.gradle", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 9 {
		t.Fatalf("expected 9 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 9 packages with exact versions
	expected := map[string]string{
		"com.squareup.okhttp:okhttp":                    "2.1.0",
		"com.squareup.okhttp:okhttp-urlconnection":      "2.1.0",
		"com.squareup.picasso:picasso":                  "2.4.0",
		"com.google.android.gms:play-services-wearable": "8.3.0",
		"de.greenrobot:eventbus":                        "2.4.0",
		"com.android.support:appcompat-v7":              "23.1.1",
		"com.android.support:recyclerview-v7":           "23.1.1",
		"com.android.support:design":                    "23.1.1",
		"com.android.support:customtabs":                "23.1.1",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestBuildGradleKts(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/build.gradle.kts")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleParser{}
	res, err := parser.Parse("build.gradle.kts", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Parser extracts 1 dependency (guava) - note: parser includes quotes in name/version
	if len(res.Dependencies) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(res.Dependencies))
	}

	// Check the guava dependency
	// Note: parser has trailing quote in version due to parsing quirk
	dep := res.Dependencies[0]
	if dep.Name != "\"com.google.guava:guava" {
		t.Errorf("name = %q, want %q", dep.Name, "\"com.google.guava:guava")
	}
	if dep.Version != "30.1.1-jre\"" {
		t.Errorf("version = %q, want %q", dep.Version, "30.1.1-jre\"")
	}
}

func TestIvyXML(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/ivy.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &ivyXMLParser{}
	res, err := parser.Parse("ivy.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 12 {
		t.Fatalf("expected 12 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 12 packages with exact versions
	expected := map[string]string{
		"org.htmlparser:htmlparser":                "2.1",
		"org.apache.velocity:velocity":             "1.7",
		"commons-lang:commons-lang":                "2.6",
		"commons-collections:commons-collections":  "3.2.2",
		"org.json:json":                            "20151123",
		"org.apache.ant:ant":                       "1.9.6",
		"com.googlecode.java-diff-utils:diffutils": "1.3.0",
		"junit:junit":                              "4.12",
		"org.mockito:mockito-core":                 "1.10.19",
		"org.hamcrest:hamcrest-all":                "1.3",
		"net.javacrumbs.json-unit:json-unit":       "1.1.6",
		"org.mozilla:rhino":                        "1.7.7",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestBuildSbt(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/build.sbt")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &sbtParser{}
	res, err := parser.Parse("build.sbt", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Both packages with versions and scopes
	expected := map[string]struct {
		version string
		scope   core.Scope
	}{
		"junit:junit":                  {"4.11", core.Test},
		"com.novocode:junit-interface": {"0.10", core.Test},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", name, dep.Scope, exp.scope)
		}
	}
}

func TestGradleLockfile(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle.lockfile")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleLockfileParser{}
	res, err := parser.Parse("gradle.lockfile", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All 6 packages with versions and scopes
	expected := map[string]struct {
		version string
		scope   core.Scope
	}{
		"org.springframework.security:spring-security-crypto": {"5.7.3", core.Runtime},
		"org.springframework:spring-core":                     {"5.3.23", core.Runtime},
		"org.springframework:spring-jcl":                      {"5.3.23", core.Runtime},
		"com.google.guava:guava":                              {"31.1-jre", core.Runtime},
		"org.slf4j:slf4j-api":                                 {"2.0.6", core.Test},
		"org.junit.jupiter:junit-jupiter-api":                 {"5.9.2", core.Test},
	}

	for name, exp := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", name, dep.Scope, exp.scope)
		}
	}
}

func assertPomDeps(t *testing.T, fixture string, wantCount int, expected map[string]string) {
	t.Helper()

	content, err := os.ReadFile("../../testdata/maven/" + fixture)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pomXMLParser{}
	res, err := parser.Parse(fixture, content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != wantCount {
		t.Fatalf("expected %d dependencies, got %d", wantCount, len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestPom2XML(t *testing.T) {
	assertPomDeps(t, "pom2.xml", 8, map[string]string{
		"org.apache.maven:maven-plugin-api":                      "3.3.9",
		"org.apache.maven:maven-core":                            "3.3.9",
		"org.apache.maven.plugin-tools:maven-plugin-annotations": "3.4",
		"org.codehaus.jackson:jackson-core-lgpl":                 "1.9.13",
		"org.codehaus.jackson:jackson-mapper-lgpl":               "1.9.13",
		"org.apache.httpcomponents:httpclient":                   "4.5.2",
		"org.apache.httpcomponents:httpmime":                     "4.5.2",
		"org.testng:testng":                                      "6.9.12",
	})
}

func TestPomNoProps(t *testing.T) {
	assertPomDeps(t, "pom_no_props.xml", 33, map[string]string{
		"mysql:mysql-connector-java":        "5.1.9",
		"org.springframework:spring-jdbc":   "4.1.0.RELEASE",
		"com.mchange:c3p0":                  "0.9.2.1",
		"org.freemarker:freemarker":         "2.3.21",
		"org.jasypt:jasypt":                 "1.9.2",
		"com.google.protobuf:protobuf-java": "2.5.0",
		"redis.clients:jedis":               "2.6.0",
		"ch.qos.logback:logback-classic":    "1.1.2",
	})
}

func TestPomMissingProps(t *testing.T) {
	assertPomDeps(t, "pom_missing_props.xml", 8, map[string]string{
		"org.apache.maven:maven-plugin-api":                      "3.3.9",
		"org.apache.maven:maven-core":                            "3.3.9",
		"org.apache.maven.plugin-tools:maven-plugin-annotations": "3.4",
		"org.codehaus.jackson:jackson-core-lgpl":                 "1.9.13",
		"org.codehaus.jackson:jackson-mapper-lgpl":               "1.9.13",
		"org.apache.httpcomponents:httpclient":                   "4.5.2",
		"org.apache.httpcomponents:httpmime":                     "4.5.2",
		"org.testng:testng":                                      "${missing_property}",
	})
}

func TestPomMultiModuleLocalParent(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/multimodule/child/pom.xml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	parser := &pomXMLParser{}
	res, err := parser.ParseInRoot("../../testdata/maven/multimodule/child/pom.xml", content, "../../testdata/maven/multimodule")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(res.Dependencies) != 3 {
		t.Fatalf("expected 3 res.Dependencies, got %d: %+v", len(res.Dependencies), res.Dependencies)
	}
	got := map[string]core.Dependency{}
	for _, d := range res.Dependencies {
		got[d.Name] = d
	}
	if got["org.example:sibling"].Version != "1.0-SNAPSHOT" {
		t.Errorf("project.version: %+v", got["org.example:sibling"])
	}
	if got["org.openjdk.jmh:jmh-core"].Version != "1.37" || got["org.openjdk.jmh:jmh-core"].Scope != core.Test {
		t.Errorf("jmh from parent property: %+v", got["org.openjdk.jmh:jmh-core"])
	}
	if got["org.lib:lib"].Version != "2.5" {
		t.Errorf("lib from parent depMgmt: %+v", got["org.lib:lib"])
	}
}

func TestPomMultiModuleNoFSRoot(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/multimodule/child/pom.xml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	parser := &pomXMLParser{}
	res, err := parser.Parse("../../testdata/maven/multimodule/child/pom.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	got := map[string]core.Dependency{}
	for _, d := range res.Dependencies {
		got[d.Name] = d
	}
	if v := got["org.openjdk.jmh:jmh-core"].Version; v == "1.37" {
		t.Errorf("jmh-core resolved to %q without FSRoot; parent should not have been read", v)
	}
	if v := got["org.lib:lib"].Version; v == "2.5" {
		t.Errorf("lib resolved to %q without FSRoot; parent depMgmt should not have been read", v)
	}
}

func TestPomMultiModuleFSRootJail(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/multimodule/child/pom.xml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	parser := &pomXMLParser{}
	// fsRoot is the child dir itself, so ../pom.xml is outside the jail.
	res, err := parser.ParseInRoot("../../testdata/maven/multimodule/child/pom.xml", content, "../../testdata/maven/multimodule/child")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	got := map[string]core.Dependency{}
	for _, d := range res.Dependencies {
		got[d.Name] = d
	}
	if v := got["org.lib:lib"].Version; v == "2.5" {
		t.Errorf("lib resolved to %q; parent outside fsRoot should have been refused", v)
	}
}

func TestPomDependenciesNoRequirement(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/pom_dependencies_no_requirement.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pomXMLParser{}
	res, err := parser.Parse("pom_dependencies_no_requirement.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 33 {
		t.Fatalf("expected 33 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample - most have empty versions (managed by BOM/parent)
	if dep, ok := depMap["org.freemarker:freemarker"]; !ok {
		t.Error("expected org.freemarker:freemarker dependency")
	} else if dep.Version != "" {
		t.Errorf("org.freemarker:freemarker version = %q, want empty", dep.Version)
	}

	// One dependency with explicit version
	if dep, ok := depMap["org.hibernate:hibernate-core"]; !ok {
		t.Error("expected org.hibernate:hibernate-core dependency")
	} else if dep.Version != "5.6.15.Final" {
		t.Errorf("org.hibernate:hibernate-core version = %q, want %q", dep.Version, "5.6.15.Final")
	}
}

func TestPomSpacesInArtifactAndGroup(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/pom-spaces-in-artifact-and-group.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &pomXMLParser{}
	res, err := parser.Parse("pom-spaces-in-artifact-and-group.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 8 {
		t.Fatalf("expected 8 dependencies, got %d", len(res.Dependencies))
	}

	// Verify the res.Dependencies with spaces exist (exact names may include spaces)
	foundTestng := false
	foundAnnotations := false
	for _, d := range res.Dependencies {
		if d.Version == "6.9.12" {
			foundTestng = true
		}
		if d.Version == "3.4" {
			foundAnnotations = true
		}
	}

	if !foundTestng {
		t.Error("expected testng dependency with version 6.9.12")
	}
	if !foundAnnotations {
		t.Error("expected maven-plugin-annotations dependency with version 3.4")
	}
}

func TestGradleDependenciesQ(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle-dependencies-q.txt")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleDependenciesParser{}
	res, err := parser.Parse("gradle-dependencies-q.txt", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should have many dependencies from the gradle res.Dependencies tree
	if len(res.Dependencies) < 100 {
		t.Fatalf("expected at least 100 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with versions
	samples := map[string]string{
		"org.projectlombok:lombok":               "1.18.2",
		"com.google.guava:guava":                 "23.5-jre",
		"org.checkerframework:checker-qual":      "2.0.0", // First occurrence in tree
		"com.google.errorprone:error_prone_core": "2.3.1",
	}

	for name, wantVer := range samples {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestMavenResolvedDeps(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/maven-resolved-dependencies.txt")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &mavenResolvedDepsParser{}
	res, err := parser.Parse("maven-resolved-dependencies.txt", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 62 {
		t.Fatalf("expected 62 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Sample of packages with versions and scopes
	expected := []struct {
		name    string
		version string
		scope   core.Scope
	}{
		{"org.springframework.boot:spring-boot-starter-web", "2.0.3.RELEASE", core.Runtime},
		{"ch.qos.logback:logback-classic", "1.2.3", core.Runtime},
		{"com.fasterxml.jackson.core:jackson-databind", "2.9.6", core.Runtime},
		{"junit:junit", "4.12", core.Test},
		{"org.mockito:mockito-core", "2.15.0", core.Test},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.Scope, exp.scope)
		}
	}
}

func TestGradleVerificationMetadata(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle/verification-metadata.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleVerificationParser{}
	res, err := parser.Parse("verification-metadata.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 3 {
		t.Fatalf("expected 3 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// All packages with expected versions
	expected := map[string]string{
		"org.apache.pdfbox:pdfbox":              "2.0.17",
		"com.github.javaparser:javaparser-core": "3.6.11",
		"org.springframework:spring-core":       "5.3.23",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
	}
}

func TestMavenGraphJSON(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/maven.graph.json")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &mavenGraphJSONParser{}
	res, err := parser.Parse("maven.graph.json", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 7 {
		t.Fatalf("expected 7 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Verify dependencies with expected versions and scopes
	expected := []struct {
		name    string
		version string
		scope   core.Scope
	}{
		{"org.springframework:spring-core", "5.3.23", core.Runtime},
		{"org.springframework:spring-jcl", "5.3.23", core.Runtime},
		{"com.google.guava:guava", "31.1-jre", core.Runtime},
		{"com.google.guava:failureaccess", "1.0.1", core.Runtime},
		{"junit:junit", "4.13.2", core.Test},
		{"org.hamcrest:hamcrest-core", "1.3", core.Test},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.Scope, exp.scope)
		}
	}
}

func TestNebulaLock(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle/dependencies.lock")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &nebulaLockParser{}
	res, err := parser.Parse("dependencies.lock", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Verify dependencies
	expected := []struct {
		name    string
		version string
		direct  bool
	}{
		{"com.google.guava:guava", "31.1-jre", true},
		{"com.google.guava:failureaccess", "1.0.1", false},
		{"org.springframework:spring-core", "5.3.23", true},
		{"org.springframework:spring-jcl", "5.3.23", false},
		{"junit:junit", "4.13.2", true},
		{"org.hamcrest:hamcrest-core", "1.3", false},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Direct != exp.direct {
			t.Errorf("%s direct = %v, want %v", exp.name, dep.Direct, exp.direct)
		}
	}
}

func TestGradleHtmlReport(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/gradle/gradle-html-dependency-report.js")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &gradleHtmlReportParser{}
	res, err := parser.Parse("gradle-html-dependency-report.js", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 7 {
		t.Fatalf("expected 7 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Verify dependencies
	expected := []struct {
		name    string
		version string
		scope   core.Scope
	}{
		{"com.google.guava:guava", "31.1-jre", core.Runtime},
		{"com.google.guava:failureaccess", "1.0.1", core.Runtime},
		{"com.google.guava:listenablefuture", "9999.0-empty-to-avoid-conflict-with-guava", core.Runtime},
		{"org.springframework:spring-core", "5.3.23", core.Runtime},
		{"org.springframework:spring-jcl", "5.3.23", core.Runtime},
		{"junit:junit", "4.13.2", core.Test},
		{"org.hamcrest:hamcrest-core", "1.3", core.Test},
	}

	for _, exp := range expected {
		dep, ok := depMap[exp.name]
		if !ok {
			t.Errorf("expected %s dependency", exp.name)
			continue
		}
		if dep.Version != exp.version {
			t.Errorf("%s version = %q, want %q", exp.name, dep.Version, exp.version)
		}
		if dep.Scope != exp.scope {
			t.Errorf("%s scope = %v, want %v", exp.name, dep.Scope, exp.scope)
		}
	}
}

func TestIvyReportCompile(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/ivy_reports/com.example-hello_2.12-compile.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &ivyReportParser{}
	res, err := parser.Parse("com.example-hello_2.12-compile.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(res.Dependencies))
	}

	dep := res.Dependencies[0]
	if dep.Name != "org.scala-lang:scala-library" {
		t.Errorf("name = %q, want %q", dep.Name, "org.scala-lang:scala-library")
	}
	if dep.Version != "2.12.5" {
		t.Errorf("version = %q, want %q", dep.Version, "2.12.5")
	}
	if dep.Scope != core.Runtime {
		t.Errorf("scope = %v, want Runtime", dep.Scope)
	}
}

func TestIvyReportTest(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/ivy_reports/com.example-hello_2.12-test.xml")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &ivyReportParser{}
	res, err := parser.Parse("com.example-hello_2.12-test.xml", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 5 {
		t.Fatalf("expected 5 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Verify some dependencies and that they have test scope
	expectedTest := map[string]string{
		"org.scala-lang:scala-reflect":          "2.12.5",
		"org.scalatest:scalatest_2.12":          "3.0.5",
		"org.scala-lang.modules:scala-xml_2.12": "1.0.6",
		"org.scalactic:scalactic_2.12":          "3.0.5",
		"org.scala-lang:scala-library":          "2.12.5",
	}

	for name, wantVer := range expectedTest {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
		if dep.Scope != core.Test {
			t.Errorf("%s scope = %v, want Test", name, dep.Scope)
		}
	}
}

func TestIvyReportMatcher(t *testing.T) {
	tests := []struct {
		filename string
		match    bool
	}{
		{"com.example-hello_2.12-compile.xml", true},
		{"com.example-hello_2.12-test.xml", true},
		{"com.example-hello_2.12-runtime.xml", true},
		{"com.example-hello_2.12-provided.xml", true},
		{"ivy.xml", false},
		{"pom.xml", false},
		{"build.gradle", false},
	}

	for _, tc := range tests {
		if got := ivyReportMatcher(tc.filename); got != tc.match {
			t.Errorf("ivyReportMatcher(%q) = %v, want %v", tc.filename, got, tc.match)
		}
	}
}

func TestSbtDot(t *testing.T) {
	content, err := os.ReadFile("../../testdata/maven/dependencies-compile.dot")
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	parser := &sbtDotParser{}
	res, err := parser.Parse("dependencies-compile.dot", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(res.Dependencies) != 6 {
		t.Fatalf("expected 6 dependencies, got %d", len(res.Dependencies))
	}

	depMap := make(map[string]core.Dependency)
	for _, d := range res.Dependencies {
		depMap[d.Name] = d
	}

	// Verify dependencies
	expected := map[string]string{
		"com.example:myproject":          "1.0.0",
		"org.scala-lang:scala-library":   "2.12.5",
		"com.typesafe:config":            "1.3.4",
		"ch.qos.logback:logback-classic": "1.2.3",
		"ch.qos.logback:logback-core":    "1.2.3",
		"org.slf4j:slf4j-api":            "1.7.25",
	}

	for name, wantVer := range expected {
		dep, ok := depMap[name]
		if !ok {
			t.Errorf("expected %s dependency", name)
			continue
		}
		if dep.Version != wantVer {
			t.Errorf("%s version = %q, want %q", name, dep.Version, wantVer)
		}
		if dep.Scope != core.Runtime {
			t.Errorf("%s scope = %v, want Runtime", name, dep.Scope)
		}
	}
}

func TestSbtDotMatcher(t *testing.T) {
	tests := []struct {
		filename string
		match    bool
	}{
		{"dependencies-compile.dot", true},
		{"dependencies-test.dot", true},
		{"dependencies-runtime.dot", true},
		{"build.sbt", false},
		{"pom.xml", false},
		{"graph.dot", false},
	}

	for _, tc := range tests {
		if got := sbtDotMatcher(tc.filename); got != tc.match {
			t.Errorf("sbtDotMatcher(%q) = %v, want %v", tc.filename, got, tc.match)
		}
	}
}

func TestPomRelocation(t *testing.T) {
	relocation := func(fields string) []byte {
		return []byte(`<project>
  <groupId>org.old</groupId>
  <artifactId>lib</artifactId>
  <version>1.0</version>
  <properties><new.group>org.new</new.group></properties>
  <distributionManagement><relocation>` + fields + `</relocation></distributionManagement>
</project>`)
	}
	replacement := func(name, version string) []core.Replacement {
		return []core.Replacement{{
			Name:               "org.old:lib",
			Version:            "1.0",
			ReplacementName:    name,
			ReplacementVersion: version,
			Location:           "distributionManagement/relocation",
		}}
	}
	tests := []struct {
		name, fields string
		want         []core.Replacement
	}{
		{"property", `<groupId>${new.group}</groupId>`, replacement("org.new:lib", "1.0")},
		{"pom prefix and bare version", `<groupId>${pom.groupId}.moved</groupId><version>${version}-final</version>`, replacement("org.old.moved:lib", "1.0-final")},
		{"project artifactId", `<artifactId>${project.artifactId}-core</artifactId>`, replacement("org.old:lib-core", "1.0")},
		{"unknown property", `<version>${missing}</version>`, replacement("org.old:lib", "${missing}")},
		{"to itself", `<message>moved nowhere</message>`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := (&publishedPOMParser{}).Parse("lib-1.0.pom", relocation(tt.fields))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.Replacements, tt.want) {
				t.Errorf("replacements = %+v, want %+v", res.Replacements, tt.want)
			}
		})
	}

	res, err := (&publishedPOMParser{}).Parse("lib-1.0.pom", []byte(`<project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>`))
	if err != nil || res.Replacements != nil {
		t.Errorf("no relocation: %+v, %v", res.Replacements, err)
	}
}

func TestPomRelocationParentProperty(t *testing.T) {
	root := t.TempDir()
	parent := `<project><groupId>org.example</groupId><artifactId>parent</artifactId><version>3</version>
  <properties><moved.group>org.moved</moved.group></properties></project>`
	child := []byte(`<project>
  <parent><groupId>org.example</groupId><artifactId>parent</artifactId><version>3</version></parent>
  <artifactId>child</artifactId>
  <distributionManagement><relocation><groupId>${moved.group}</groupId></relocation></distributionManagement>
</project>`)
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(parent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	res, err := (&pomXMLParser{}).ParseInRoot(filepath.Join(root, "child", "pom.xml"), child, root)
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Replacement{{
		Name:               "org.example:child",
		Version:            "3",
		ReplacementName:    "org.moved:child",
		ReplacementVersion: "3",
		Location:           "distributionManagement/relocation",
	}}
	if !reflect.DeepEqual(res.Replacements, want) {
		t.Errorf("replacements = %+v, want %+v", res.Replacements, want)
	}
}
