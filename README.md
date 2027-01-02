# manifests

A Go library for parsing package manager manifest and lockfiles. Extracts dependencies with version constraints, scopes, and integrity hashes.

## Installation

```bash
go get github.com/git-pkgs/manifests
```

## Usage

```go
package main

import (
    "fmt"
    "os"
    "github.com/git-pkgs/manifests"
)

func main() {
    content, _ := os.ReadFile("package.json")
    result, err := manifests.Parse("package.json", content)
    if err != nil {
        panic(err)
    }

    fmt.Printf("Ecosystem: %s\n", result.Ecosystem)
    fmt.Printf("Kind: %s\n", result.Kind)
    fmt.Printf("Package: %s %s\n", result.Name, result.Version)
    for _, dep := range result.Dependencies {
        fmt.Printf("  %s@%s (%s)\n", dep.Name, dep.Version, dep.Scope)
    }
}
```

## Supported Ecosystems

| Ecosystem | Manifests | Lockfiles |
|-----------|-----------|-----------|
| alire | alire.toml | |
| alpine | APKBUILD | |
| apm | apm.yml | apm.lock.yaml, apm.lock |
| arch | PKGBUILD | |
| asdf | .tool-versions | |
| bazel | MODULE.bazel | |
| bower | bower.json | |
| brew | Brewfile | Brewfile.lock.json |
| buf | buf.yaml | buf.lock |
| cargo | Cargo.toml | Cargo.lock |
| carthage | Cartfile, Cartfile.private | Cartfile.resolved |
| chef | metadata.rb, metadata.json, Berksfile, Policyfile.rb | Berksfile.lock, Policyfile.lock.json |
| clojars | project.clj, deps.edn, bb.edn | |
| cocoapods | Podfile, *.podspec | Podfile.lock |
| composer | composer.json | composer.lock |
| conan | conanfile.txt, conanfile.py | conan.lock |
| conda | environment.yml, environment.yaml | conda-lock.yml |
| cpan | cpanfile, Makefile.PL, Build.PL, dist.ini, META.json, META.yml | cpanfile.snapshot |
| cran | DESCRIPTION | renv.lock |
| crystal | shard.yml | shard.lock |
| deno | deno.json, deno.jsonc | deno.lock |
| docker | Dockerfile, Dockerfile.*, docker-compose.yml, docker-compose.yaml, compose.yml, compose.yaml | |
| dub | dub.json, dub.sdl | |
| elm | elm.json, elm-package.json | |
| flix | flix.toml | |
| fpm | fpm.toml | |
| gem | Gemfile, gems.rb, *.gemspec | Gemfile.lock, gems.locked |
| git | .gitmodules | |
| github-actions | .github/workflows/*.yml, .github/workflows/*.yaml, action.yml, action.yaml | .github/workflows/actions.lock |
| golang | go.mod, Godeps, glide.yaml, Gopkg.toml | Godeps.json, glide.lock, Gopkg.lock, vendor.json, go-resolved-dependencies.json, vendor/manifest, go.graph, go.mod.graph, go.modgraph |
| guix | manifest.scm, *-manifest.scm | |
| hackage | *.cabal, stack.yaml, cabal.project | stack.yaml.lock, cabal.config, cabal.project.freeze |
| haxelib | haxelib.json | |
| helm | Chart.yaml, requirements.yaml | Chart.lock, requirements.lock |
| hex | mix.exs, gleam.toml, rebar.config, *.app.src | mix.lock, rebar.lock |
| ips | *.p5m | |
| jsonnet | jsonnetfile.json | jsonnetfile.lock.json |
| julia | Project.toml, REQUIRE | Manifest.toml |
| lean | lakefile.toml, lakefile.lean | lake-manifest.json |
| luarocks | *.rockspec | |
| maven | pom.xml, ivy.xml, build.gradle, build.gradle.kts, build.sbt, build.mill, build.sc, *.pom, dependencies.properties (*-dependencies.properties), libs.versions.toml (*.versions.toml), *-<version>.module (build/publications/*/module.json), META-INF/MANIFEST.MF (OSGi) | gradle.lockfile, gradle-dependencies-q.txt, maven-resolved-dependencies.txt, maven.graph.json, verification-metadata.xml, dependencies.lock, gradle-html-dependency-report.js, dependencies-*.dot, *-compile.xml, *-test.xml, *-runtime.xml, *-provided.xml, build.sbt.lock |
| meson | meson.build | |
| nimble | *.nimble | |
| nix | flake.nix | flake.lock, nix/sources.json, npins/sources.json |
| pre-commit | .pre-commit-config.yaml, prek.toml | |
| npm | package.json | package-lock.json, npm-shrinkwrap.json, yarn.lock, .pnp.cjs, .pnp.js, .pnp.data.json, pnpm-lock.yaml, shrinkwrap.yaml, bun.lock, bun.lockb, npm-ls.json |
| nuget | *.csproj, *.vbproj, *.fsproj, *.nuspec, packages.config, Directory.Packages.props, Project.json | packages.lock.json, paket.lock, project.assets.json, *.deps.json, Project.lock.json |
| opam | opam, *.opam | |
| pub | pubspec.yaml | pubspec.lock |
| puppet | Puppetfile | |
| pypi | requirements.txt, *requirements*.in, requirements/**/*.in, requirements/**/*.txt, Pipfile, pyproject.toml, setup.py, setup.cfg, pants.toml, *.dist-info/METADATA, PKG-INFO | Pipfile.lock, poetry.lock, pdm.lock, uv.lock, pip-dependency-graph.json, pip-resolved-dependencies.txt, pylock.toml, pylock.*.toml, pip-inspect.deplock |
| rpm | *.spec | |
| swift | Package.swift, Package@swift-*.swift | Package.resolved |
| terraform | *.tf, *.tofu | .terraform.lock.hcl |
| vagrant | Vagrantfile | |
| vcpkg | vcpkg.json, ports/*/CONTROL | |

### Julia package URLs

Julia package URLs include the package UUID from `Project.toml` or
`Manifest.toml`. A project dependency has a versionless PURL, while a
lockfile dependency includes its resolved version when available. Entries
without a UUID, including dependencies from legacy `REQUIRE` files, have
an empty PURL. `Manifest.toml` is read in both formats: `[[deps.Name]]`
tables (Julia 1.7 and later) and top-level `[[Name]]` tables (Julia 1.6
and earlier).

### Buf output

For [Buf module configuration](https://buf.build/docs/configuration/v2/buf-yaml/#deps),
the parser reads only the external modules in `deps`. It does not report the
workspace's own modules, local paths, plugins or policies. A manifest preserves
a declared label or commit in `Version`; an unpinned dependency leaves it empty.
The [lockfile](https://buf.build/docs/configuration/v2/buf-lock/) supplies the
resolved commit and, when recorded, the opaque module digest in `Integrity`.
The v1/v1beta1 lock layout records the registry, owner and repository
separately; v2 records their combined module name. A lockfile without a
`version` uses the v1beta1 layout; a manifest requires a version.

Modules have build scope. Manifest entries are direct; the lockfile does not
distinguish direct and transitive dependencies. Entries retain the
registry-qualified module name in `Name` and `buf` in `Ecosystem`. Their PURL
is empty because Buf has no registered PURL type.

### Jsonnet Bundler

For [Jsonnet Bundler](https://github.com/jsonnet-bundler/jsonnet-bundler),
`jsonnetfile.json` reports direct Git and local dependencies in source order.
Each declaration points to its zero-based `dependencies/<index>` location.
Local directories stay as literal paths without a PURL. The parser never
opens them.

Git dependency names include the host, repository and optional subdirectory.
For example, two libraries under `lib/alerts` and `lib/dashboards` in the same
repository have distinct names and Git PURL subpaths. The manifest keeps the
requested ref in `Version` and leaves the PURL unversioned. The lockfile
reports only Git pins, with the commit in `Version` and the PURL, and any
`sum` in `Integrity`. Directness is unknown for lockfile entries.

### npm workspace links

In v2/v3 `package-lock.json` and `npm-shrinkwrap.json`, linked packages retain
their literal `resolved` path in `Source` with kind `path`, not in `RegistryURL`.
Their PURL does not include a `repository_url` qualifier for the local path.
Their version remains empty when the link entry has no version. Workspace
target entries are not reported as separate dependencies; packages installed
under a workspace's `node_modules` directory are still included.

### Swift output

Swift manifests are read without executing Swift, so variables, conditions,
helper functions and interpolated strings are not evaluated. Packages used by
test targets get `test` scope, and plugin and macro dependencies get `build`.
A package used in several places takes the widest scope, and a regular helper
target used only by tests still counts as `runtime`. If any target reference
doesn't match a declared package or local target, every dependency keeps the
`runtime` default.

`Package.resolved` pins are `Direct: false`, since the file doesn't record which
pins are direct. A pin with no release version uses its revision as `Version`.

### Haskell project output

`stack.yaml` reports its `extra-deps` as direct runtime dependencies under an
`extra-deps/<name>` location. A Hackage entry such as `text-2.0.2@sha256:...`
gives the exact version, plus the sha256 as `Integrity` when present. A string
without that package identifier form, such as `my-package` or
`dir3/my-other-package`, is a local path as in Stack. Git, GitHub and archive
entries plus local paths are source-only entries named by their location with
`NoPURL` set. Git and GitHub sources keep `commit` in
`Ref`, while each of several `subdirs` gives its own entry with the subdir in
`Rel`. The resolver, the project's own `packages` and `flags` are not
dependencies, so they are not reported.

`cabal.project` reports `extra-packages` as direct dependencies and each
`source-repository-package` stanza as a source-only entry, keeping `tag` in
`Ref`, `branch` in `Branch` and each `subdir` in `Rel`. Package archives listed
by URL under `packages` are source-only entries too. Versioned `constraints`
are reported with `Direct` unset because they narrow the build plan rather
than add packages. A `setup.` qualifier gives build scope. Flag, `installed`
and `source` constraints carry no version and are skipped. Entries inside
`if`, `elif` and `else` blocks keep the condition in `Marker`, for example
`!(os(windows)) && impl(ghc >= 9.6)`, without evaluating it.

### Clojure deps.edn output

`deps.edn` and babashka's `bb.edn` are read as EDN, so comments, commas,
`#_` discards, tagged literals and metadata are handled. Values nested more
than 100 levels deep are a parse error. Top-level `:deps` are runtime
dependencies under a `deps/<lib>` location. In `:aliases`, the `:extra-deps`,
`:replace-deps` and `:deps` of each alias are reported under
`aliases/<alias>/<key>/<lib>`. An alias whose name contains `test` gives test
scope, `build` gives build scope and any other alias gives development scope.
`:override-deps` and `:default-deps` only adjust versions, so they are not
reported.

A `:mvn/version` coordinate keeps its version. A `$classifier` suffix on the
lib is dropped from `Name`, while the location keeps it. Git coordinates use
the `git` source kind with `:git/sha` (or the older `:sha`) in `Ref`,
`:git/tag` in `Tag` and `:deps/root` in `Rel`. When `:git/url` is absent, the
URL is inferred from an `io.github`, `io.gitlab`, `io.bitbucket`,
`org.codeberg` or `ht.sr` lib (and their `com.`, `org.` and `page.` forms) as
tools.deps does. Namespaced maps
such as `#:mvn{:version "1.11.1"}` are read with their keys qualified, so they
behave like the long form. `:local/root` uses the
`path` source kind. A coordinate with none of these keys is skipped. In
`bb.edn`, `:pods` are babashka pods rather than libraries, so they are not
reported.

### Erlang output

`rebar.config` and `*.app.src` are read as Erlang terms, the way
`file:consult/1` reads them, so comments, quoted atoms, binaries and maps are
handled. A file that is not valid term syntax, such as one using macros, is a
parse error, as is one with terms nested more than 100 levels deep.

`rebar.config` reports top-level `deps` with runtime scope under a
`deps/<app>` location. `deps` inside `profiles` use test scope for the `test`
profile, runtime scope for `prod` and development scope for any other profile.
`plugins` and `project_plugins` use build scope wherever they appear. A version
string is kept as written, such as `"~> 3.9"`. `{App, {pkg, Name}}` reports the
Hex package `Name` while the location keeps `App`. Git sources keep a `branch`,
`tag` or `ref` in `Branch`, `Tag` or `Ref`, while `git_subdir` keeps its
directory in `Rel`. Other version control sources use the `url` kind. A rebar2
version regex next to a source, such as `".*"`, is not a version and is dropped.

`*.app.src` sets `Name` and `Version` from the application name and `vsn`, as
well as `Licenses` from `licenses`. A `vsn` of `git` or a command tuple is not
a version, so it is left empty. Entries in `applications` and
`included_applications` are runtime dependencies without versions, while those
in `optional_applications` have optional scope. Applications that ship with
Erlang/OTP or Elixir, such as `kernel`, `stdlib` and `logger`, are not packages,
so they are skipped.

### Bundler lockfile output

Each gem in the `specs` of a `Gemfile.lock` or `gems.locked` is one locked
file, so platform gems such as `nokogiri (1.16.5-arm64-darwin)` and
`nokogiri (1.16.5-x86_64-linux)` are separate dependencies. `Version` drops the
platform, which goes in the PURL's `platform` qualifier instead:
`pkg:gem/nokogiri@1.16.5?platform=arm64-darwin`. A gem without a platform keeps
a plain PURL, which names the pure Ruby gem. `CHECKSUMS` entries match by name,
version and platform, so each file gets its own `Integrity`.

### vcpkg CONTROL output

Classic vcpkg ports declare their dependencies in `ports/<port>/CONTROL`. The
first paragraph sets the package `Name` from `Source` and `Version` from
`Version`. Its `Build-Depends` entries are runtime dependencies. Each later
`Feature` paragraph contributes its `Build-Depends` with optional scope, under a
`Feature/<feature>/Build-Depends/<name>` location. Requested features such as
`core` and `ssl` in `curl[core,ssl]` go in `Extras`. A platform qualifier such
as `(!windows&!osx)` goes in `Marker` without being evaluated. A port enabling
one of its own features, such as `curl[openssl]` inside the curl port, is not
reported as a dependency.

### APM output

APM Git dependencies use Ecosystem `git` and a `pkg:git` PURL built from the
repository host and path. A repository subpath, such as one skill in a
monorepo, becomes the PURL subpath, so two subpackages at one commit stay
distinct. The split between repository and subpath follows APM's host rules:
GitHub hosts (`github.com`, `*.ghe.com`) use two repository segments and
lowercase them. Azure DevOps hosts (`dev.azure.com`, `ssh.dev.azure.com`,
`*.visualstudio.com`) drop `_git` and the SSH `v3/` prefix. Hosts that APM
configures through environment variables are not visible offline. Lockfile
Git entries use `resolved_commit` as `Version`, so a commit change is visible
even when the package's display version is unchanged. Installation aliases do
not change identity.

Local paths, registry and marketplace packages, MCP servers and LSP servers
have no PURL. Local paths, registry and marketplace packages keep their
location in `Source`, as do MCP servers from a registry and remote MCP servers
with a `url`. String and object LSP entries and stdio MCP servers carry no
`Source`, since their `command` is an executable rather than a package
location. A registry dependency's `Source.Value` is the registry URL from
`apm.yml`'s `registries`, or the registry name when `apm.yml` does not declare
it. Plain shorthand routes to the default registry only when `apm.yml` declares
`registries.default`; a default set in the user's APM config is not visible
offline. `<self>` is excluded. Lockfile `depth` sets `Direct` and `is_dev` sets
development scope.

Lockfile hashes are kept as `Artifacts` with distinct roles: `archive` for a
registry archive, `tree` for the materialized package tree and
`deployed:<path>` for each deployed file. Only the archive hash is also
reported as `Integrity`. Lockfile versions `"1"` and `"2"` are supported. The
unratified version `"3"` and any `replacements` table are rejected, because a
replacement can install a different source than the declared repository.

## Lockfile Feature Support

| Lockfile | Registry URL | Integrity | Scope | Direct |
|----------|:------------:|:---------:|:-----:|:------:|
| package-lock.json | ✓ | ✓ | ✓ | ✓ |
| npm-shrinkwrap.json | ✓ | ✓ | ✓ | ✓ |
| yarn.lock | ✓ | ✓ | | |
| .pnp.cjs, .pnp.js, .pnp.data.json | | | | ✓ |
| pnpm-lock.yaml | ✓ | ✓ | ✓ | |
| shrinkwrap.yaml | ✓ | ✓ | ✓ | |
| bun.lock | ✓ | ✓ | | |
| bun.lockb | ✓ | ✓ | ✓ | ✓ |
| npm-ls.json | ✓ | ✓ | ✓ | |
| deno.lock | | ✓ | | |
| .github/workflows/actions.lock | | ✓ | | ✓ |
| Gemfile.lock | ✓ | ✓ | | ✓ |
| gems.locked | ✓ | ✓ | | ✓ |
| Cargo.lock | ✓ | ✓ | | |
| Cartfile.resolved | | | | |
| Chart.lock | ✓ | | | ✓ |
| requirements.lock | ✓ | | | ✓ |
| poetry.lock | ✓ | ✓ | ✓ | |
| Pipfile.lock | ✓ | ✓ | ✓ | |
| pdm.lock | | ✓ | ✓ | |
| uv.lock | ✓ | ✓ | | |
| pylock.toml | | ✓ | | |
| pylock.*.toml | | ✓ | | |
| pip-inspect.deplock | | ✓ | | ✓ |
| pip-resolved-dependencies.txt | | | | |
| pip-dependency-graph.json | | | | |
| composer.lock | ✓ | ✓ | ✓ | |
| Podfile.lock | | ✓ | | ✓ |
| mix.lock | | ✓ | | |
| rebar.lock | | ✓ | | |
| pubspec.lock | ✓ | ✓ | | ✓ |
| conan.lock | | | ✓ | |
| conda-lock.yml | ✓ | ✓ | ✓ | |
| cpanfile.snapshot | | | | |
| packages.lock.json | | ✓ | | ✓ |
| paket.lock | | | | |
| project.assets.json | | ✓ | | |
| *.deps.json | | ✓ | | |
| Project.lock.json | | ✓ | | |
| stack.yaml.lock | | ✓ | | |
| cabal.config | | | | |
| cabal.project.freeze | | | | |
| Godeps.json | | | | |
| glide.lock | | | | |
| Gopkg.lock | | | | |
| vendor.json | | | | |
| go-resolved-dependencies.json | | | ✓ | ✓ |
| vendor/manifest | | | | |
| go.graph | | | | ✓ |
| go.mod.graph | | | | ✓ |
| go.modgraph | | | | ✓ |
| Manifest.toml | | | | |
| gradle.lockfile | | | ✓ | |
| gradle-dependencies-q.txt | | | ✓ | |
| maven-resolved-dependencies.txt | | | ✓ | |
| maven.graph.json | | | ✓ | |
| verification-metadata.xml | | | | |
| dependencies.lock | | | ✓ | ✓ |
| gradle-html-dependency-report.js | | | ✓ | |
| dependencies-*.dot | | | ✓ | |
| *-compile.xml, *-test.xml, *-runtime.xml, *-provided.xml | | | ✓ | |
| build.sbt.lock | | ✓ | ✓ | |
| renv.lock | | ✓ | | |
| shard.lock | | | | |
| flake.lock | | ✓ | | |
| jsonnetfile.lock.json | | ✓ | | |
| nix/sources.json, npins/sources.json | | ✓ | | |
| Brewfile.lock.json | | ✓ | | ✓ |
| lake-manifest.json | ✓ | | | ✓ |
| Package.resolved | | | | |
| apm.lock.yaml, apm.lock | | ✓ | ✓ | ✓ |
| .terraform.lock.hcl | ✓ | | ✓ | |

**nix/sources.json, npins/sources.json:** pass the path including the parent
directory. `nix/sources.json` is a niv lockfile and `npins/sources.json` is an
npins lockfile, at any depth. A bare `sources.json` is not identified. For npins, the
repository owner and name or GitLab project path identify the dependency,
falling back to the pin key. The resolved revision takes precedence over the
pin's version. Container pins use the image digest. A channel without a
version keeps its hash in `Integrity` and has an empty `Version`.

**build.sbt.lock:** written by the [sbt-dependency-lock](https://github.com/stringbean/sbt-dependency-lock) plugin. Only `lockVersion: 1`, the one version the plugin writes, is accepted. Each entry's `org` and `name` give `Name` as `org:name`. Every artifact hash is kept in `Artifacts`, keyed by its file name. The plugin names a file from the artifact's name, type and extension, as `<name>.jar` for a `jar` or `bundle` and `<name>-<type>.<extension>` otherwise, as in `<name>-test-jar.jar` or `<name>-pom.pom`, without the classifier. When exactly one artifact is named `<name>.jar` its hash is also `Integrity` as `sha1-<hex>`. A classified jar of type `jar` is written with the main jar's name, so an entry with two `<name>.jar` artifacts has no `Integrity`. `Scope` comes from the configurations the module was resolved in: `Runtime` when any configuration other than `test`, `provided` and `optional` is listed, otherwise `Optional` for `provided` or `optional` (as in `build.sbt`), otherwise `Test`. The file does not say which modules are direct, so `DirectKnown` is false.

**pnpm shrinkwrap.yaml:** pnpm 1 and 2 wrote their lockfile as `shrinkwrap.yaml` (`shrinkwrapVersion: 3`), which is unrelated to npm's `npm-shrinkwrap.json`. It is read by the `pnpm-lock.yaml` parser. Its package keys can carry peer dependencies as an extra path segment, as in `/acorn-jsx/5.1.0/acorn@6.3.0`, which is dropped from `Version` like the `_peer` suffix of `pnpm-lock.yaml` v5 keys and the `(peer)` suffix of later ones. A git-hosted key such as `github.com/user/repo/<sha>`, in either file, is reported from its `name` and `version` fields, including when the key carries a peer suffix. Its codeload tarball is a `url` `Source` with a `download_url` qualifier, as below. Local packages are skipped, keyed as `file:` and `link:` in pnpm 5 or as `name@file:` and `name@link:` in pnpm 6 and later.

**npm-ls.json:** the `npm ls --json` tree is walked with package names in sorted order, and each installed version is reported once. A package installed at two versions, such as `ms` 2.1.3 at the top and 2.0.0 under `debug`, gives both entries, as the `package-lock.json` parsers do. Where one version appears in several places, the first in that order supplies its fields, so the result is the same on every run.

**CPAN modules in several sections:** a module that is in several sections of `Makefile.PL`, `Build.PL`, `META.json` or `META.yml` is reported once. Its scope and version are those of the first section in the order runtime, configure, build, test, develop, with `recommends` of `META.yml` last. In `META.json` the other phases come last, and within a phase the order is `requires`, `recommends`, `suggests`. Modules under `conflicts` are not dependencies and are left out.

**package-lock.json Git dependencies:** a package installed from Git in `package-lock.json`, `npm-shrinkwrap.json` or `npm-ls.json` is returned with a `git` or `github` `Source`, the repository in `Value`, the resolved commit in `Ref`, and an empty `RegistryURL`. Its PURL has the repository and commit in a `vcs_url` qualifier, as in `pkg:npm/a@1.2.3?vcs_url=git%2Bssh:%2F%2Fgit%40github.com%2Fowner%2Fa.git%40<sha>`, so it differs from the PURL of the registry package with the same name and version. In `lockfileVersion: 1` the lockfile's `version` field stores the commit for a Git entry, so its `Version` is empty. A tarball URL entry in the same lockfile version also has an empty `Version`, with a `url` `Source` and the URL in a `download_url` qualifier. For a package from another registry, the `repository_url` qualifier is the registry the tarball was served from: `https://npm.example.com` for `https://npm.example.com/a/-/a-1.0.0.tgz`, `https://npm.pkg.github.com` for a GitHub Packages URL such as `https://npm.pkg.github.com/download/@owner/a/1.0.0/<sha>`, and `https://npm.jsr.io` for a JSR URL such as `https://npm.jsr.io/~/11/@jsr/std__path/1.0.8.tgz`. Any other `http` or `https` `resolved` URL is a tarball URL entry, with a `url` `Source`, a `download_url` qualifier and an empty `RegistryURL`. Userinfo is removed from `http` and `https` URLs, including `git+https` ones, while a `git+ssh` URL such as `git+ssh://git@github.com/owner/a.git` is returned with `git@`.

**yarn.lock and pnpm-lock.yaml sources:** `yarn.lock` and `pnpm-lock.yaml` entries follow the same rules. In a yarn v1 `resolved` URL the `#` suffix of a tarball is its sha1 checksum and is dropped, while for a Git repository it is the commit. Yarn v1 writes a Git repository over `https` without `git+`, as in `https://github.com/owner/a.git#<sha>`, so there an `http` or `https` URL ending in `.git` is reported as `git+https://github.com/owner/a.git`. A pnpm `resolution` with `commit` and `repo` and a Yarn 2+ `#commit=` resolution are always Git, so any `http` or `https` repository gets `git+`, including a bare project path such as `https://git.example.com/group/proj`. Yarn 2 and later read the `resolution` field: `name@<repository>#commit=<sha>` is a Git entry and `name@https://...` is a tarball, while `npm:`, `workspace:` and `patch:` locators keep an empty `RegistryURL`. pnpm Git entries come from a `resolution` with `commit` and `repo`, inline or as a block. pnpm's scp-style `git@github.com:owner/a.git` and an `ssh://git@github.com/owner/a.git` URL in either lockfile are reported as `git+ssh://git@github.com/owner/a.git`. A pnpm entry keyed by a Git or tarball URL, such as `a@git+ssh://git@github.com/owner/a.git#<sha>`, takes `Version` from its `version` field, which pnpm writes only when the package sets one. Without it `Version` is empty, like a `lockfileVersion: 1` Git entry in `package-lock.json`. Any other key keeps its own version. Tarballs from `registry.yarnpkg.com` keep it as their `repository_url`, since only `registry.npmjs.org` is the default npm registry for PURLs.

**Yarn Plug'n'Play:** `.pnp.cjs` (Yarn 3 and later), `.pnp.js` (Yarn 2) and `.pnp.data.json` (written when `pnpEnableInlining` is false) are read from their `packageRegistryData`. Each package is reported once, with `virtual:` peer dependency instances merged into the package they wrap and a `patch:` package reported at the version it patches. Packages a workspace depends on are `Direct`. Git packages carry a `git` `Source` with the commit as `Ref` and tarball URLs a `url` `Source`, both without a `Version`, since the file does not record one. Workspaces and local `link:`, `portal:`, `file:` and `exec:` packages are skipped. The file records no scope or integrity.

**bun.lockb:** the binary lockfile Bun wrote before `bun.lock` is read directly, without running Bun. Only format 2 is accepted, which is the only one Bun 1.x reads. Registry packages carry their version, tarball URL and integrity. GitHub, Git and tarball URL packages carry a `Source` with the resolved commit or URL and no `Version`. Packages the root or a workspace depends on are `Direct`. Scope comes from the paths that reach a package from a workspace: `runtime` when one avoids dev and optional edges, `optional` when one avoids dev edges and `development` otherwise. The root, workspaces and local `file:` and `link:` packages are skipped.

**Supplement files:** go.sum is parsed as a supplement rather than a lockfile. It provides integrity hashes that can be matched against go.mod dependencies by name and version, but it doesn't represent a standalone dependency tree.

**Fortran Package Manager** (`fpm.toml`) reports root and executable
dependencies as runtime, `dev-dependencies` and example dependencies as
development, and test dependencies as test. Registry entries keep their
namespace in `Source.Value` and their declared `v` in `Version`. Git URLs,
branches, tags, revisions and local paths stay in `Source`. A metapackage
keeps its explicit `*`. Requested features appear in `Extras`. Dependencies
enabled by a feature carry its path in `Marker`, including any compiler or
platform condition such as `features.fast.linux`. Feature dependencies and
feature executables are optional, while examples and tests retain their
development and test scopes. The parser reports the package version only
when it starts with a digit. It does not read version files, fetch
dependencies or assign PURLs.

**Meson:** `meson.build` reports the literal project name, version, and license
(string or list), plus direct `dependency()` lookups using the first positional name when
alternative names are supplied. Literal dependency version constraints (strings or
lists of strings) are preserved; other expressions are left unknown. Only an
explicit `native: true` lookup has build scope; other lookups have runtime
scope. A lookup may target pkg-config or CMake, so it has no PURL. Calls
in conditional branches describe declarations, not the resolved build.
The parser skips lookups with computed first names and unsupported
escapes. It does not run Meson, expand variables, evaluate conditions or
follow imports, subdirectories or subprojects.

**Flix:** The package name in `flix.toml` keeps the full `github:owner/repo`
identifier used by dependents. It falls back to the legacy name if no
repository is given.
The manifest lists GitHub packages as version strings or inline
tables. A local `mount` does not change the `github:owner/repo` identity.
Maven dependencies use Maven coordinates and direct JARs keep their download
URL without a PURL. Parsing does not fetch any of these sources.

Flix's `packages.lock` (format 1) is a `Supplement`. The parser skips
unrecognized package IDs as Flix does. It keeps every recorded version of
each recognized package, including versions for which
only the manifest was read. Each entry keeps the `toml` and optional `fpkg`
hashes in `Artifacts`. Only the archive hash populates `Integrity`. Match
entries by name and version. The file does not identify the selected version
or which dependencies are direct.

**Terraform and OpenTofu:** `.terraform.lock.hcl`, written by `terraform init`
and `tofu init`, is read as HCL without evaluating any expression. Templates
and heredocs, which a generated lock never contains, are a parse error rather
than a guess. Each `provider "<hostname>/<namespace>/<type>"` block is one
dependency named `<namespace>/<type>`, with its `version` and with
`https://<hostname>` as `RegistryURL`. Its PURL is
`pkg:terraform/<namespace>/<type>@<version>`, plus a `repository_url`
qualifier for any host but `registry.terraform.io`, such as
`registry.opentofu.org`. A non-empty `constraints` value, the combined
constraints from the configuration, is a `Requests` entry located as
`provider/<address>`, path escaped. Every `h1:` hash (the unpacked provider
package) and `zh:` hash (the SHA-256 of its zip archive) is kept in
`Artifacts` with the role `package` or `zip`. A provider version has one
package per platform and the file does not record which hash belongs to
which, so `Integrity` is left empty. As Terraform does, the parser skips
`module` blocks, providers without a `version`, addresses that are not in
normalized `hostname/namespace/type` form, built-in and legacy providers and
any later lock for a provider already seen. The hostname must be lowercase
dot-separated labels of letters, digits and hyphens with an optional numeric
port, so userinfo, a query, a fragment or a percent-escape never reaches
`RegistryURL` or the PURL. The file does not record which
providers are direct.

Terraform and OpenTofu configuration files (`*.tf` and `*.tofu`) are read one
file at a time with the same reader, so no variable, module or other file in
the directory is read. Here templates and heredocs are values the parser
skips rather than errors. Two kinds of entry are declarations and direct
`runtime` dependencies:

- Each `terraform { required_providers { ... } }` entry, located as
  `terraform/required_providers/<local name>`. The object form gives `source`
  and `version`, and the legacy string form gives only a version. As in
  Terraform, a missing `source` implies `hashicorp/<local name>`, except that
  the local name `terraform` implies the built-in provider, and a source
  naming only a type, such as `aws`, gets the `hashicorp` namespace. The
  source is case-folded. An entry whose source is not a literal string, a
  built-in provider such as `terraform.io/builtin/terraform` and a local name,
  namespace or type that is not lowercase letters, digits and single dashes
  without a leading or trailing dash are skipped.
- Each top-level `module "<name>"` block with a literal `source`, located as
  `module/<name>`. The source is classified in Terraform's order. A `./` or
  `../` path is a `path` `Source`. A registry address
  `[<hostname>/]<namespace>/<name>/<system>`, with any `//subdir` dropped,
  is named `<namespace>/<name>/<system>` with its `version` constraint.
  Anything else is a remote package named by the module's own name, without a
  PURL. `git::` and `git://` URLs, `git@host:path`, `github.com/...` and
  `bitbucket.org/...`, also after `git::`, are a `git` `Source` with the URL
  Terraform clones, `?ref=` as `Ref` and a `//subdir` as `Rel`. Other getters
  such as `s3::`, `gcs::` and `hg::` and plain `http(s)` archives are a `url`
  `Source`. Credentials and every other query parameter are dropped, because
  go-getter reads keys such as `sshkey` and `aws_access_key_secret` from the
  query. A version on a remote module is ignored, as Terraform rejects it.
  Sources Terraform would read as an absolute path or another shorthand are
  skipped.

Registry entries get a `terraform` PURL without a version. A hostname other
than `registry.terraform.io` sets `RegistryURL` and a `repository_url`
qualifier. In a `.tofu` file, which only OpenTofu reads, a hostless address
resolves against `registry.opentofu.org`. A `.tf` file can be used by either
tool, so its hostless addresses use the Terraform registry. A package called
by several module blocks is one dependency with the first version, while each
call stays a declaration.

**Puppetfile:** the `mod`, `forge` and `moduledir` declarations read by r10k and librarian-puppet are parsed without evaluating Ruby. Each `mod` is a direct `runtime` dependency and a declaration located as `mod/<name>`, path escaped. `Name` is the module title with `/` written as `-`, so `puppetlabs/apache` and `puppetlabs-apache` both give `puppetlabs-apache`. The module type follows r10k's order:

- Git, from `:git` or `type: 'git'` with `source`. The URL is the `git` `Source` with userinfo removed, and the last of `:branch`, `:tag`, `:commit`, `:ref` and `:version` fills `Branch`, `Tag` or `Ref`, since each replaces the others in r10k. `:branch => :control_branch` follows the control repo branch, so it leaves `Branch` empty. A librarian-puppet `:path` is the subdirectory in `Rel`.
- Local, from a true `:local` or `type: 'local'`, is a `path` `Source` under the current `moduledir` (`modules` by default), as in `modules/site`.
- Forge, from a version string, `:latest`, no argument or `type: 'forge'` with `version`, needs an `owner/name` title. `:latest` and a missing version leave `Version` empty. librarian-puppet constraints such as `'>= 1.0', '< 2.0'` are joined as `>= 1.0, < 2.0`.
- Tarball, from `type: 'tarball'`, is a `url` `Source`, and a SHA-256 `version` or `checksum` is `Integrity` as `sha256-<hex>`.
- librarian-puppet `:github_tarball` gives a `github` `Source` and `:path` alone a `path` `Source`.

Each `forge` URL is kept in `Sources` as a `registry` entry. Subversion modules are skipped, since no `Source` kind describes them, as are modules with a title r10k rejects, with an interpolated string or other Ruby expression as an argument or inside a block, conditional or method definition, including a brace block and an `x = if` expression. Comments, `=begin` blocks, heredoc bodies, `%w()` and other percent literals, regular expressions and anything after `__END__` are not read. Double-quoted strings decode Ruby's escapes, such as `\u002f` for `/`, while one with interpolation or a `\c` or `\M-` escape is not a literal.

**Config files:** package manager configuration that redirects installs to another registry is parsed with kind `config` and fills `Registries` instead of `Dependencies`. `.npmrc` is a config file too and still reports `Publication.Provenance`.

| File | Ecosystem | Entries |
|------|-----------|---------|
| `.npmrc` | npm | `registry`, `@scope:registry` |
| `.yarnrc.yml` | npm | `npmRegistryServer`, `npmScopes.<scope>.npmRegistryServer` |
| `pip.conf`, `pip.ini` | pypi | `index-url` (replaces), `extra-index-url` (supplements) |
| `.cargo/config.toml`, `.cargo/config` | cargo | `[source.<name>]` `replace-with` chains ending at a `registry` or at a `[registries.<name>]` `index` |
| `.bundle/config` | gem | `BUNDLE_MIRROR__<source>` and `BUNDLE_MIRROR__ALL` |

## API

### Parse

Parses a manifest or lockfile and returns extracted dependencies.

```go
func Parse(filename string, content []byte, opts ...Options) (*ParseResult, error)
```

By default parsing reads only the supplied content. Pass `Options{FSRoot: root}`
with an absolute or working-directory-relative filename to allow Maven parent
POMs and setuptools file-backed dependencies within that directory. Setuptools
reads at most 64 files and 4 MiB across declared dynamic groups using `os.Root`.
No Python code runs. Check each diagnostic's `Location` and `Message` for
incomplete extraction. Valid declarations are still returned.

`ParseResult.Requirements` contains declared constraints, separate from dependencies.
Each `Requirement` has a `Kind` (runtime, toolchain, package-manager or edition), a
`Name` and a `Constraint`. Multiple Ruby constraints are joined with `, `. An
explicitly empty constraint has an entry, while a missing declaration has none.

The parsers read npm `engines` and `packageManager`, Go `go` and `toolchain`,
Python `requires-python` and `python_requires`, Cargo `rust-version` (runtime) and `edition`,
Pants `pants_version` (toolchain) and Ruby `required_ruby_version`. For example, `pnpm@9.1.0` gives name `pnpm`
and constraint `9.1.0`. Go toolchain values keep their `go` prefix.

### Identify

Returns the ecosystem and kind for a filename without parsing.

```go
func Identify(filename string) (ecosystem string, kind Kind, ok bool)
```

### IdentifyAll

Returns all matching ecosystems for a filename (some files match multiple parsers).

```go
func IdentifyAll(filename string) []Match
```

### Ecosystems

Returns a list of supported ecosystems.

```go
func Ecosystems() []string
```

### DiscoverManifests

Discovers root manifests, GitHub Actions workflows, and declared Cargo, Go,
npm/Yarn, and pnpm workspace members. Root config files, including
`.cargo/config.toml`, `.cargo/config` and `.bundle/config`, are reported with
kind `config`. Discovery is repository-aware while
`Parse` remains a pure single-file operation.

```go
reader := manifests.NewFSReader(os.DirFS("."))
found, warnings := manifests.DiscoverManifests(reader)
```

Callers reading historical revisions can implement `RepositoryReader` over a
Git tree. Paths and glob patterns are rooted, slash-separated repository paths.
Workspace records set `ParentPath` to the configuration that selected them.
Warnings report malformed workspace configuration or failed lookups without
discarding manifests that were discovered successfully.

### DiscoverVendors

Discovers package-manager vendor roots and exact package identities stored in
the repository. The initial implementation recognizes npm `node_modules`
trees exposed by the supplied reader, Go `vendor/modules.txt`, Python
`[tool.vendoring]` configuration, and Cargo directory sources selected through
`.cargo/config.toml` or `.cargo/config`.

```go
reader := manifests.NewFSReader(os.DirFS("."))
found, warnings := manifests.DiscoverVendors(reader)
```

`VendorDiscovery.Roots` classifies each vendor directory by ecosystem and
records the configuration or inventory that selected it. Each
`VendoredDependency` has `Kind == Vendor`, an exact package identity and PURL,
its vendor root, and the evidence file from which the identity was read.
Results are normalized and deterministic. Invalid configuration, unreadable
evidence, and incomplete package identities are returned as warnings without
discarding successful discoveries.

## Types

This module is pre-v1 and exported result structs may gain additive metadata
fields in minor releases. Use keyed composite literals when constructing
`Dependency`, `Declaration`, or `ParseResult` values.

### Dependency

```go
type Dependency struct {
    Name        string              // Package name
    Version     string              // Version constraint or resolved version
    Scope       Scope               // runtime, development, test, build, optional
    Integrity   string              // Opaque verification value, when available
    Artifacts   []ArtifactIntegrity // Per-file verification values, when recorded
    Requests    []DependencyRequest // Explicit constraints selecting this lockfile entry
    Direct      bool                // True if declared directly, false if transitive
    DirectKnown bool                // Whether the source establishes directness
    PURL        string              // Package URL (pkg:ecosystem/name@version)
    Ecosystem   string              // Ecosystem name, in the same form as ParseResult.Ecosystem
    NoPURL      bool                // Source-only entry with no known package identity
    RegistryURL string              // Source registry URL (if non-default)
    Source      Source              // Explicit Git, path, or ecosystem source override
    Extras      []string            // Requested optional features, such as Python extras
    Marker      string              // Environment marker, as written and not evaluated
}
```

When `DirectKnown` is true, `Direct` distinguishes direct from transitive
dependencies. Elm, go.mod, Go module graphs and resolved dependencies, pip
inspect, npm package locks, Yarn PnP, Bun binary locks, APM, Bundler, CocoaPods,
GitHub Actions locks, Gradle dependency locks, Lake, NuGet and Pub can report
this relationship. Without that evidence (for example, in go.sum or Swift
Package.resolved), `DirectKnown` is false and `Direct` retains its previous value.

For pnpm v6 and v9 lockfiles, `Requests` records each importer entry with an explicit
`specifier` and matching resolved package key. Each request keeps its original
`Name` (including aliases), `Constraint`, `Scope`, `Importer` and opaque
`Location` in source order. Top-level v6 groups use importer `.`.
Different importers can select the same `Version` with different constraints.
Missing request metadata leaves the slice nil. This does not add entries to
`Declarations` or change dependency ordering.

`Integrity` is an opaque verification value derived from the source file. The
digest encoding remains ecosystem-specific, and parsers may add an algorithm
prefix such as `sha256-` when the source stores it separately. That prefix does
not imply Subresource Integrity: the digest may use hexadecimal, base64, Nix
base32, or another ecosystem-specific form. Consumers should only decode or
convert the value with knowledge of the source format.

`Artifacts` records verification values for individual files of a package
version when the source lists them separately. Flix's `packages.lock`, for
example, can record both a package's `flix.toml` manifest and its `.fpkg`
archive with the same algorithm. Each record keeps its file's role, so a
manifest digest is never mistaken for an archive digest. For `uv.lock` the
records are named after the files, so the digest of a downloaded wheel can be
looked up by its file name. For `Brewfile.lock.json` they are named after the
platforms of the bottles, such as `arm64_sonoma`, and `Integrity` is the digest
of the first one in alphabetical order:

```go
type ArtifactIntegrity struct {
    Artifact  string // File role or name, in the source format's own terms (e.g. "toml", "fpkg")
    Algorithm string // Hash algorithm as named by the source (e.g. "sha256"), if any
    Digest    string // Hash value in the source's encoding, without the algorithm
}
```

One package version stays one `Dependency` however many files it records.
`Parse` sorts each dependency's records by artifact, algorithm and digest, then
drops exact duplicates, so output does not depend on parser iteration order.
`Artifacts` is optional and independent of `Integrity`. Parsers that do not
record per-file values leave it nil, with their `Integrity` values unchanged.

Compatibility: adding `Artifacts` means unkeyed `Dependency` struct literals no
longer compile, so construct values with keyed fields. Because the field is a
slice, `Dependency` values can no longer be compared with `==` or used as map
keys; compare them with `reflect.DeepEqual` or by the fields you need. In JSON
the field is tagged `omitempty`, so encoded dependencies without artifact
records are unchanged.

When a dependency comes from a non-default registry, the PURL includes a `repository_url` qualifier (e.g., `pkg:npm/foo@1.0.0?repository_url=https://npm.mycompany.com/`). Default registries like registry.npmjs.org, pypi.org, and rubygems.org are not included in the PURL.

A file can refer to packages from more than one ecosystem, such as `npm:`
imports in `deno.json`. A parser marks those entries by setting `Ecosystem` to
an ecosystem name in the same form as `ParseResult.Ecosystem`. `Parse` sets
`Ecosystem` on every dependency, using the file's ecosystem when the parser did
not set one, so consumers never need to fall back to `ParseResult.Ecosystem`.
Entries with `NoPURL` keep an empty `Ecosystem` because they have no package
identity.

`Parse` resolves each dependency's PURL in this order:

1. `NoPURL` leaves the PURL empty. Source-only entries, such as direct download
   URLs, keep their location in `Source` without an invented package identity.
2. A PURL supplied by the parser is preserved as written. A parser that
   supplies a PURL from another ecosystem should also set `Ecosystem`.
3. Otherwise the PURL is built from `Ecosystem`. Manifest PURLs omit the
   version. Lockfile and supplement PURLs include it.

`Declaration` follows the same rules and its PURL always omits the version.

### Declaration

```go
type Declaration struct {
    Name        string   // Package name
    Version     string   // Version requirement as written in the manifest
    Scope       Scope    // runtime, development, test, build, optional
    Direct      bool     // Direct rather than generated or transitive
    PURL        string   // Versionless Package URL
    Ecosystem   string   // Ecosystem name, in the same form as ParseResult.Ecosystem
    NoPURL      bool     // Source-only entry with no known package identity
    Location    string   // Opaque parser-defined identity within the manifest
    Source      Source   // Explicit source override as written
    Extras      []string // Requested optional features, such as Python extras
    Marker      string   // Environment marker, as written and not evaluated
    Requirement string   // Original requirement text, when written as one string
}
```

Python requirements written as PEP 508 strings keep their extras and
environment marker. This covers `requirements.txt`, the `[project]`
dependencies, optional dependencies and `build-system.requires` of
`pyproject.toml`, `setup.cfg`, `setup.py`, Pants plugins and `Requires-Dist` headers in
Python Core Metadata (`*.dist-info/METADATA` and `PKG-INFO`). For the requirement below, `Name` is `requests` and `Version` is
`>=2`, while `Extras` is `["socks"]` and `Marker` is `python_version < '3.12'`:

```text
requests[socks]>=2; python_version < '3.12'
```

The formats that report declarations (`requirements.txt`, `pyproject.toml`, `pants.toml`,
`*.dist-info/METADATA` and `PKG-INFO`) set the same fields there, with the whole string in `Requirement`. Markers are
not evaluated, so a package listed twice under different markers gives two
entries. A direct reference such as `pip @ https://...` has an empty `Version`.
In `requirements.txt`, per-requirement options such as `--hash` and line
continuations are not part of the requirement.

`pyproject.toml` reports each `build-system.requires` entry with `build` scope
and a declaration under `build-system/requires`. The `build-backend` value is
a module path rather than a package, so it is not recorded.

In [`pants.toml`](https://v2.pantsbuild.org/stable/reference/global-options#plugins),
`[GLOBAL]` entries in `plugins` and `plugins.add` have `build` scope. Direct
references retain their source and omit the PyPI PURL. The parser skips
`plugins.remove` and `backend_packages`, which lists Python modules that
may already be built in or supplied by the project.

`*requirements*.in` and `requirements/**/*.in` files are pip-tools inputs and
use the `requirements.txt` parser, so `-c` and `-r` lines are skipped. Named
PEP 751 lockfiles such as `pylock.dev.toml` use the `pylock.toml` parser.

`pip-inspect.deplock` is the JSON report of `pip inspect`, as saved by
DepLock. Each installed distribution is reported with runtime scope while
`Direct` follows the `requested` flag. Entries without a name are skipped.
Packages installed from a direct URL keep it as their `Source`: Git checkouts
use the `git` kind with the commit in `Ref`. Any other `file://` URL, whether
a local directory or a locally built archive, uses the `path` kind. Remaining
URLs use the `url` kind. An archive's sha256 becomes `Integrity`.

Declarations preserve source-level references without applying inheritance,
merging, interpolation, or other effective-model resolution. Consumers can use
`Location` to match the same logical entry across edits, but should not parse
its ecosystem-specific value. A declaration PURL omits the version because the
raw requirement may be a range or property expression. When a parser supplies
its own PURL or `Ecosystem`, `Parse` uses it so one manifest can refer to
packages from different ecosystems. Otherwise `Parse` builds the PURL from the
file's ecosystem and records that ecosystem in `Ecosystem`.

`Direct` distinguishes explicit requirements from generated or transitive
entries when the source format records that distinction, such as `go.mod`.

### Source

```go
type Source struct {
    Kind   SourceKind // registry, git, path, github, or url
    Value  string     // Literal URL, path, or ecosystem coordinate
    Branch string     // Literal branch selector
    Tag    string     // Literal tag selector
    Ref    string     // Literal revision selector
    Rel    string     // Literal repository-relative package path
}
```

`Source` records source syntax without claiming that dependency resolution
used that location. Manifest-level source configuration is preserved in
`ParseResult.Sources` in declaration order. An explicit dependency override is
stored on both its `Dependency` and `Declaration`; dependencies with no
override have an empty `Source`. `RegistryURL` remains reserved for resolved or
otherwise attributable package registries and is not used for Git repositories
or local paths. Chef Git and GitHub sources also retain literal `branch`, `tag`,
`ref`, and `rel` options without resolving them.

Direct artifact or catalog URLs, such as Vagrant `box_url` values, use the
`url` source kind and retain the complete literal URL.

In `deno.json`, remote URL imports use the `url` source kind. Local path and
`file:` imports use the `path` source kind. Both are source-only entries named
by their import map key, with `NoPURL` set. Runtime builtins such as `node:fs`,
inline `data:` modules and bare values are not reported as dependencies.

In `package.json`, a dependency whose spec installs from outside the npm
registry is a source-only entry with `NoPURL` set, and its spec stays as
`Version`. `github:` specs and bare `owner/repo` shorthands use the `github`
source kind. `git+`, `git://` and `git@` URLs use the `git` kind, as do
`gitlab:`, `bitbucket:` and `gist:` specs. All of these keep the part after
`#` in `Ref`. Tarball URLs use the `url` kind. `file:`, `link:` and `portal:`
specs and relative, absolute or `~/` paths use the `path` kind, and so do
`workspace:` specs, which link a package from the same workspace. Registry
ranges, dist-tags, `npm:` aliases and `catalog:` specs keep their npm PURL. `jsr:`
specs, which pnpm installs from JSR, get the same name, version and `deno` PURL
as the matching `deno.json` import.

In `renv.lock`, packages installed from a repository use the `registry` source
kind with the recorded repository name. CRAN packages keep a `cran` PURL, as
do packages from Posit Package Manager recorded as `RSPM`, `PPM` or `P3M`.
Bioconductor packages, including those from repositories such as `BioCsoft`,
use a `bioconductor` PURL. Packages from other repositories keep a `cran` PURL
with a `repository_url` taken from the lockfile's repository list, or from the
repository value when it is a URL. A repository with no known URL has no
package identity. GitHub packages use the `github` source kind with an
`owner/repo` value. GitLab and Bitbucket packages use the `git` source kind
with a `gitlab::owner/repo` or `bitbucket::owner/repo` coordinate. `git`, `URL`
and `Local` packages use the `git`, `url` and `path` source kinds with their
recorded `RemoteUrl`. Git sources keep `RemoteSha`, or `RemoteRef` when no
commit is recorded, in `Ref` and `RemoteSubdir` in `Rel`. These source-only
entries and packages with an unrecognised source have `NoPURL` set. Packages
with no recorded source keep a `cran` PURL.

Parsers that do not preserve source locations leave `Declarations` empty.
Declarations are available for `package.json`, Cargo manifests, `go.mod`, Python
requirements files, `pyproject.toml`, `pants.toml`, Python Core Metadata
(`*.dist-info/METADATA` and `PKG-INFO`), GitHub Actions workflows, `gleam.toml`, `flix.toml`,
`jsonnetfile.json`, `pom.xml`, Gradle version catalogs, Gradle module metadata, Ivy-style
`dependencies.properties`, OSGi `META-INF/MANIFEST.MF`, NuGet project and package files,
`Directory.Packages.props`, pnpm catalogs in `pnpm-workspace.yaml`, Chef
manifests, Terraform and OpenTofu `*.tf` and `*.tofu` files and `Vagrantfile`. The Maven
parser includes parents, dependencies, dependency management, plugins, plugin
dependencies, plugin management, build extensions and their profile-scoped
forms.

Published POMs (`<artifact>-<version>.pom`, as found in a Maven repository or
next to a vendored jar) are parsed like `pom.xml`, except that the parent is
never read from disk, even with `FSRoot` set. A published POM's parent lives
in the repository under its own coordinates, so its default `../pom.xml` is an
unrelated file. Versions inherited from the parent keep their `${...}` form.

Ivy-style `dependencies.properties` files list Maven coordinates as Java
properties, either as `name=group:artifact:version` or as
`group:artifact=version`. A trailing classifier, as in
`group:artifact:version:classifier`, is dropped from the package. Lines are
split at the first unescaped `=`, because keys carry `:`. Comments,
continuation lines and escapes such as `\:` follow `java.util.Properties`.
A repeated key replaces the earlier value, even when the new value is not a
coordinate. A ` #` note after a version is
dropped. Entries that are not coordinates, such as `version.gax=2.31.2`, are
skipped. Group and artifact must use Maven id characters (`A-Z`, `a-z`,
`0-9`, `_`, `.`, `-`) and the group needs a letter. A version cannot contain
`/`, so URLs and times such as `12:30:45` are skipped too. Each entry is a declaration located by its path escaped key. It is
also a direct dependency, keeping the first version of a package named twice. A
`<prefix>-dependencies.properties` file takes its scope from the prefix:
`test` or `tests` is `test`, `dev`, `devel` or `development` is
`development`, `build` is `build`, `optional` is `optional` and anything
else is `runtime`.

OSGi bundle manifests (`META-INF/MANIFEST.MF`, as in Eclipse plug-in
projects) are read within fixed bounds. Only the main section, before the
first blank line, is read, with continuation lines joined and header names
matched case-insensitively as `java.util.jar.Manifest` does. A manifest
without a valid `Bundle-SymbolicName`, such as a plain jar's, gives an empty
result. Otherwise the symbolic name and `Bundle-Version` are the result's
`Name` and `Version`, and only the bundle-level `Require-Bundle` and
`Fragment-Host` headers are read. `Import-Package` names Java packages that
any bundle may export, so it is not read. Each bundle named by those headers
is a direct declaration located as `<header>/<name>`, path escaped, such as
`Require-Bundle/org.eclipse.core.runtime`. A bundle listed again gets a
numeric suffix such as `/2`. Its `bundle-version` is kept as written, as in
`[3.33.0,4.0.0)`, and `resolution:=optional` gives `optional` scope. Clauses are split outside quoted values. Names that are not OSGi
symbolic names and the framework's own `system.bundle` are skipped. Bundle
symbolic names are not Maven coordinates, so these entries have no PURL or
ecosystem. Each bundle is also a direct dependency, keeping its first
version.

pnpm catalogs offer a version range that workspace packages opt into with a
`catalog:` specifier, so each entry is a declaration without a matching
dependency, like a `PackageVersion` in `Directory.Packages.props`. The default
`catalog` is located as `catalog/<name>` and each named catalog under
`catalogs` as `catalogs/<catalog>/<name>`, both path escaped. Ranges are kept
as written, except that an `npm:` alias reports the real package. A
`package.json` that uses `catalog:` keeps that specifier as its version, since
`Parse` reads one file at a time.

Gradle version catalogs (`gradle/libs.versions.toml` and other
`*.versions.toml` files) work the same way: a build script opts into an entry
with `libs.<alias>`, so each entry is a declaration without a matching
dependency. Each `[libraries]` entry is a `runtime` declaration named
`group:artifact`, located as `libraries/<alias>`. Each `[plugins]` entry is a
`build` declaration named after its plugin marker artifact,
`<id>:<id>.gradle.plugin`, located as `plugins/<alias>`. Aliases are path
escaped. A `version.ref` is resolved from `[versions]`. A rich version reports
`strictly`, else `require`, else `prefer`, as written. Entries without a
version, such as those managed by a BOM, have an empty `Version`. `[bundles]`
only group library aliases and add nothing.

Gradle module metadata (published `<artifact>-<version>.module` files and the
`build/publications/<name>/module.json` files Gradle generates before
publishing) reports each variant's `dependencies` as both dependencies and
declarations. `dependencyConstraints` only take part when something else brings
the module in, so they are declarations alone. A variant served by another
module through `available-at` is a declaration of that module. Declarations
are located as `variants/<variant>/dependencies/<group:module>`,
`variants/<variant>/dependencyConstraints/<group:module>` and
`variants/<variant>/available-at/<group:module>`, with requested capabilities
appended to keep them unique. Versions report `strictly`, else `requires`, else
`prefers`. Dependencies are merged by name across variants and are `test` only
when every variant listing them is a `testFixtures` variant. The file's own
name and version come from `component`, except when `component.url` marks the
file as one part of a larger component. Published files must have a hyphen
before the version, which keeps Drupal's PHP `*.module` files out.

### Replacement

```go
type Replacement struct {
    Name               string // Package the directive targets
    Version            string // Targeted version; empty targets every version
    ReplacementName    string // Package used instead, when the replacement is a package
    ReplacementVersion string // Version of ReplacementName, when given
    Source             Source // Replacement that is not a package, such as a local directory
    Patch              string // Patch file applied to the package, as written
    Location           string // Opaque parser-defined identity within the manifest
}
```

`Replacements` records directives that substitute the package or source used
for another package, in source order. `Parse` does not apply them, so
`Dependencies` still reports each requirement as written. A `go.mod` replace
only takes effect when that file is the main module, which `Parse` cannot know.
`go.mod` replace directives are recorded with a `path` source for a local
directory and a `ReplacementName` otherwise. `Declarations` omit modules named
on the left side of a replace directive.

`Edges` lists which package depends on which, in lockfile order, as
`Edge{From, To}` pairs of `DependencyRef{Name, Version, RegistryURL}`, so two
versions of one package stay distinct. Only `Cargo.lock` fills it so far. An
entry that names no package, or more than one, is left out and reported in
`Diagnostics`.

`Declaration.NameRange` and `VersionRange` give the byte offsets of a
declaration in the input, as `SourceRange{Start, End}` with `End` exclusive, so
`input[r.Start:r.End]` is the text. For `package.json` they cover the whole
JSON string literal, quotes included and escapes undecoded; `NameRange` is the
dependency key even when `Name` is an alias target. Both are nil for formats
that do not report positions.

`package.json` records npm `overrides`, Yarn `resolutions` and the
`pnpm.overrides` and `pnpm.patchedDependencies` fields, block by block and in
source order within each block. `pnpm-workspace.yaml` is parsed as an npm
supplement for the `overrides` and `patchedDependencies` that pnpm 10 keeps
there, alongside its catalogs. `Name` is the package a key targets: the last package of a nested npm
override, a Yarn path such as `parent/**/child` or a pnpm chain such as
`parent>child`. A version range in the key, as in `child@^1`, becomes
`Version`. A pnpm selector splits at its first `>` that is not a comparison,
so `parent>foo@>2` targets `foo` at `>2`. Values are kept as written: `npm:`
aliases become a `ReplacementName`, while a range such as Yarn's `npm:4.17.21`
stays the `ReplacementVersion` of the same package. Git, GitHub, URL and local
values become a `Source`, while patch files and Yarn `patch:` descriptors
become a `Patch`. A patch of the target itself leaves `ReplacementName` empty,
so it is only set when another package is used instead. Anything else,
including `$name` references and pnpm's `-`, is the `ReplacementVersion`.
Nested npm overrides are read 32 objects deep. Deeper objects are skipped.

`Cargo.toml` records `[patch.<source>]` entries, located by source and key,
and `[replace]` entries, whose package ID spec gives `Name` and `Version`. A
spec such as `https://github.com/example/foo#1.0.0` takes the name from the
URL. A `path`, `git` or `registry` key becomes the `Source` while a `version`
key or a version string becomes the `ReplacementVersion`. Values of any other
type are skipped.

`pom.xml` and published `.pom` files record a
`<distributionManagement><relocation>` with the POM's own coordinates as
`Name` and `Version` and the relocation target as `ReplacementName` and
`ReplacementVersion`, located as `distributionManagement/relocation`. Parts
the relocation omits keep the POM's own group, artifact and version, as Maven
does. Its values are interpolated like the rest of the effective POM,
including `${project.*}`, `${pom.*}` and properties inherited from a parent
read under `FSRoot`. Unknown properties stay as written. A relocation that
names no new coordinates is not recorded.

### Metadata

```go
type Metadata struct {
    Summary                *string  // Short description, when kept separate
    Description            *string  // Description as written
    DescriptionContentType *string  // Declared media type of Description
    Keywords               []string // Keywords or tags
    Homepage               *string  // Declared home page URL
    Links                  []Link   // Other declared URLs
    Readme                 *string  // Declared README path, not read
}

type Link struct {
    Label string // The format's own term, such as "repository"
    URL   string // As written
}
```

`Metadata` holds descriptive package fields. A nil pointer or slice means the
field is absent, while a pointer to `""` or an empty `Keywords` slice means the
manifest declares it empty. `Links` is nil when no URL is declared. A declared
README stays a path: `Parse` does not read it, even when `FSRoot` is set.

`package.json` fills `Description`, `Keywords` and `Homepage`, with
`repository`, `bugs` and each `funding` entry as `Links`. A value of an
unexpected type is treated as absent rather than failing the parse. `.nuspec`
fills `Summary` and `Description` verbatim, `Keywords` from `tags` split on
white space, `Homepage` from `projectUrl` plus `Readme` from `readme`, with the
`repository` URL, `licenseUrl` and `iconUrl` as `Links`.
`*.app.src` fills `Description` from `description`, with each `links` entry as
a `Links` item under its own label.
Python Core Metadata (`*.dist-info/METADATA` and `PKG-INFO`) fills `Summary`,
`Keywords`, `Homepage` (from `Home-page`), `Links` (from repeated
`Project-URL` headers), `DescriptionContentType` (from
`Description-Content-Type`), and `Description` from the message body or legacy
`Description` header, without reading files from disk.

### Registry

```go
type Registry struct {
    URL      string // Registry URL, with any userinfo removed
    Scope    string // npm scope, Cargo source or Bundler source it applies to; empty for every package
    Replaces bool   // Used instead of the default rather than in addition to it
    File     string // Filename passed to Parse
}
```

These files often hold credentials. `Parse` never returns them: only registry
keys are read, so token, password and auth keys are skipped. Userinfo is also
removed from every URL and URL-shaped scope, so a result is safe to log or store.
Values are literal, so environment references such as `${NPM_REGISTRY}` are
kept as written. Cargo directory, local registry and git replacements are not
registries and are omitted; `DiscoverVendors` reports directory sources.

### ParseResult

```go
type ParseResult struct {
    Ecosystem        string       // npm, gem, pypi, golang, cargo, etc.
    Kind             Kind         // manifest, lockfile, supplement or config
    Name             string       // the package's own name, when the format declares one
    Version          string       // the package's own version, when declared
    Licenses         []string     // raw declared license values
    LicenseFile      string       // manifest-relative path to a declared license file
    Requirements     []Requirement // declared package constraints
    Digest           string       // file-level verification value, when present
    Dependencies     []Dependency
    Declarations     []Declaration
    Replacements     []Replacement // Replace or override directives, not applied
    Edges            []Edge        // Which package depends on which, for lockfiles that record it
    Registries       []Registry    // Registry redirection configuration, without credentials
    Sources          []Source      // Ordered manifest-level source declarations
    Scripts          map[string][]string // Hook or task names with ordered commands or paths
    Publication      Publication   // Package publication settings
    Metadata         Metadata      // Descriptive package fields
    ExtractionStatus ExtractionStatus // Optional completeness of static extraction
    Diagnostics      []Diagnostic  // Location and reason for incomplete extraction
}
```

For recognized `setup.py` calls, `ExtractionStatus` distinguishes a completely
read set of supported literal dependency declarations (`complete`, which can
be empty) from declarations that could not all be resolved (`partial`).
A missing or unrecognized setup call also reports `partial`. Partial results
include diagnostics and best-effort matches, which may include strings from
expressions or alternative branches that never run. Other parsers
leave the status unspecified. This is static analysis, not a guarantee of
the dependencies a dynamic build will install.

`Name` and `Version` are populated for manifest formats that declare their own package identity (Cargo.toml `[package]`, package.json `"name"`, go.mod `module`, `.gemspec`, and so on). They are empty for lockfiles and for dependency-only files like Gemfile or requirements.txt.

`Licenses` contains decoded values as declared by the manifest; it does not normalize them into SPDX expressions. `LicenseFile` is populated when a format explicitly identifies a license file. Both are empty for formats without license metadata.

`Digest` contains a file-level verification value when the format defines one. For `Chart.lock`, it covers the dependency declarations from `Chart.yaml` and is separate from each dependency's `Integrity` value.

`Scripts` contains declared commands, callbacks or script paths, including named tasks as well as install hooks. For example, `result.Scripts["postinstall"]` holds the command from npm's `scripts.postinstall`. Lists preserve declaration order; empty declarations are omitted.

`Publication.Provenance` preserves an explicit package provenance setting. It is a pointer so callers can distinguish an omitted setting from `false`. The npm parsers read `publishConfig.provenance` and `.npmrc`'s `provenance` key; the value describes configuration and does not prove that a registry received an attestation.

| Format | Script declarations |
| --- | --- |
| `package.json`, `composer.json`, `shard.yml`, .NET `project.json` | Entries in `scripts` |
| `Cargo.toml` | `package.build`, under `build`; explicit `true` produces `build.rs`, `false` produces no entry |
| `.gemspec` | Literal `extensions` arrays, `%w` lists and `<<` additions |
| `.podspec` | Quoted or heredoc `prepare_command` |
| `deno.json` | Task strings and task objects' `command` values, under the task name |
| `dub.json` | Build, generate and run commands; platform suffixes are retained, with `configurations/<name>/`, `buildTypes/<name>/` and `subPackages/<name>/` prefixes for nested declarations |
| `.csproj`, `.vbproj`, `.fsproj` | `PreBuildEvent`, `PostBuildEvent` and direct `Exec` commands under `Target/<name>` |
| `pyproject.toml` | Poetry's build script under `tool.poetry.build`, and PDM's explicit `tool.pdm.build.custom-hook` |
| OPAM | `build`, `install`, `remove`, `run-test`, `build-test` and `build-doc`, each as a raw field value retaining arguments and filters |
| `APKBUILD`, `PKGBUILD` | Unindented `install` assignments, under `install`, without shell expansion |

Parsing does not execute scripts, evaluate conditions or follow script paths. Ruby string bodies retain source escapes and heredoc indentation. Dynamic Ruby expressions and arbitrary build code are not resolved. A missing entry does not establish that a package has no install hooks: files such as an undeclared `build.rs` or `deps/build.jl` require separate filesystem discovery.

Chef cookbook and Vagrant box PURLs remain empty while `chef` and `vagrant`
are only candidate Package URL types without accepted name and namespace rules.
Alire crate and Puppet module PURLs are empty too, because Alire and Puppet
have no registered Package URL type.

### Octave package descriptions

GNU Octave and R both name their package description `DESCRIPTION`, so
`Identify` reports `cran` for the filename alone and `Parse` decides from the
content. A file with a `Name` field and no `Package` field is read as an Octave
package, with `Ecosystem` `octave`; a file with a `Package` field, or with
neither, is read as R. Octave lowercases keywords before it reads
them, so `name: demo` is also read as an Octave package. `Depends` entries
become direct runtime dependencies. `BuildRequires` is not read: it lists
system libraries for distribution packagers. The `octave`
entry in `Depends` is reported as a runtime `Requirement` instead of a
dependency, as `R` is skipped for R packages. `License` is kept whole as one
value because Octave allows free text there. Octave PURLs are empty, because
Octave has no registered Package URL type.

### Alire manifests

`alire.toml` supplies the crate `name`, `version` and `licenses` (a string or a
list). Each `depends-on` entry is a direct runtime dependency whose `Version`
is the range as written (`^1.0.0`, `*`). `depends-on` may be a table or an
array of tables. An entry under a `case(variable)` key keeps its condition in
`Marker`, for example `os=linux`; the condition is not evaluated. Keys are
copied through verbatim: `...` is the default branch, so it gives
`os=...`, and an alternation such as `homebrew|macports` gives
`distribution=homebrew|macports`. A `pins` entry with a `path`, or with a
`url` and optional `commit`, `branch` or `subdir`, is reported as a
replacement and as the `Source` of a matching dependency, so a registry
dependency can be told apart from a local or Git override. A pin with only a
`version` is reported as a replacement with `ReplacementVersion` set and no
`Source`.

### Vendor Discovery

```go
type VendorDiscovery struct {
    Roots        []VendorRoot
    Dependencies []VendoredDependency
}

type VendorRoot struct {
    Path       string
    Ecosystem  string
    ConfigPath string
}

type VendoredDependency struct {
    Name         string
    Version      string
    Ecosystem    string
    Kind         Kind
    PURL         string
    RootPath     string
    EvidencePath string
}
```

### Kind

```go
const (
    Manifest   Kind = "manifest"   // Declared dependencies with version constraints
    Lockfile   Kind = "lockfile"   // Resolved dependencies with exact versions
    Supplement Kind = "supplement" // Provides extra data (e.g. integrity hashes) for a manifest's dependencies
    Vendor     Kind = "vendor"     // Exact package identity stored under a vendor root
    Config     Kind = "config"     // Package manager configuration, such as registry settings
)
```

### Scope

```go
const (
    Runtime     Scope = "runtime"
    Development Scope = "development"
    Test        Scope = "test"
    Build       Scope = "build"
    Optional    Scope = "optional"
)
```

## License

[MIT](LICENSE).
