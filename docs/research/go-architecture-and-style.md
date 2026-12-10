# Go architecture and code style: sourced findings

Verified on 2026-12-09. Each claim links to its owner's source; quotes are verbatim. **Not verified** marks what I could not confirm in a primary source. Sections 1 to 6 are facts; section 7 holds proposals.

Two findings touch the spec directly:

- go.dev lists **go1.27.5** as the latest stable release; the spec pins 1.27.1 ([downloads][dl]).
- Bubble Tea is at **v2.3.0**, module `charm.land/bubbletea/v2`, where `View()` returns `tea.View`, not `string`. Bubbles is `charm.land/bubbles/v2`. teatest v2 is the experimental `github.com/charmbracelet/x/exp/teatest/v2`, and its `go.mod` still requires `charm.land/bubbletea/v2 v2.0.0-rc.1` (see section 6).

[dl]: https://go.dev/dl/?mode=json

## 1. Layout

**Official module layout** ([go.dev "Organizing a Go module"][layout]). It offers guidelines by project type, not rules, and gives no numeric size limits.

- Files: "A Go package can be split into multiple files, all residing within the same directory".
- Supporting packages: "Larger packages or commands may benefit from splitting off some functionality into supporting packages. Initially, it's recommended placing such packages into a directory named `internal`". It also says: "It's recommended to keep packages in `internal` as much as possible."
- Commands: "A common convention is placing all commands in a repository into a `cmd` directory; while this isn't strictly necessary in a repository that consists only of commands, it's very useful in a mixed repository". Servers keep the Go packages "in the `internal` directory" and "all Go commands together in a `cmd` directory".

**`internal/` semantics.** "Code in or below a directory named "internal" is importable only by code that shares the same import path above the internal directory" ([go command][internal]). Go 1.4 introduced the rule, and from Go 1.5 the go command enforces it in every repository ([Go 1.4 notes][go14]).

**Package names.**

- "Good package names are short and clear. They are lower case, with no `under_scores` or `mixedCaps`." The post also says: "Avoid repetition", "Avoid meaningless package names", "Break up generic packages", and "Packages named `util`, `common`, or `misc` provide clients with no sense of what the package contains." (Sameer Ajmani, 2015, [Package names][pkgnames].)
- "packages are given lower case, single-word names" and "the package name is the base name of its source directory", for example `bufio.Reader`, not `BufReader` ([Effective Go][eg-names]). Effective Go says it dates from 2009 and is not actively updated.
- "Avoid meaningless package names like util, common, misc, api, types, and interfaces." ([Code Review Comments][crc-pkg].)

**Google Go Style Guide.**

- Package size ([best practices][gbp-size]): "putting your entire project in a single package would likely make that package too large. When something is conceptually distinct, giving it its own small package can make it easier to use." The coupling test: "if the user must import both packages in order to use either in any meaningful way, combining them together is usually the right thing to do."
- File size ([best practices][gbp-size]):
  - "Go style is flexible about file size [...] it is usually not a good idea to have a single file with many thousands of lines in it, or having many tiny files. There is no "one type, one file" convention". "files should be focused enough that a maintainer can tell which file contains something, and the files should be small enough that it will be easy to find once there."
  - "The standard library often splits large packages to several source files, grouping related code by file." Its examples are `csv` (reader.go and writer.go) and `http` (client.go, server.go and cookie.go). A `doc.go` file for the package doc is optional.
- Generic names ([util packages][gbp-util]): "Naming a package just `util`, `helper`, `common` or similar is usually a poor choice (it can be used as part of the name though)."
- CLIs ([complex CLIs][gbp-cli]): "You are not required to place each subcommand in a separate package, and it is often not necessary to do so." "If your code can be used both as a library and as a binary, it is usually beneficial to separate the CLI code and the library, making the CLI just one more of its clients."
- Principles, in order: Clarity, Simplicity, Concision, Maintainability, Consistency. "It is more important that code be easy to read than easy to write." ([guide][gguide].)

**golang-standards/project-layout is not official.**

- Its own README says: "This is NOT an official standard defined by the core Go dev team." ([repo][psl].)
- Russ Cox (rsc) opened [issue #117][rsc117] on 2021-04-09. In it he wrote: "the vast majority of packages in the Go ecosystem do not put the importable packages in a pkg subdirectory", "what is described here is just very complex, and Go repos tend to be much simpler", and "It is unfortunate that this is being put forth as "golang-standards" when it really is not."
- In a [later comment][rsc117b] on 2021-04-28, he gave the minimal standard: "Put a LICENSE file in your root / Put a go.mod file in your root / Put Go code in your repo, in the root or organized into a directory tree as you see fit. That's it." He added: "It is not required to put commands in cmd/. It is not required to put packages in pkg/."

[layout]: https://go.dev/doc/modules/layout
[internal]: https://pkg.go.dev/cmd/go#hdr-Internal_packages
[go14]: https://go.dev/doc/go1.4#internalpackages
[pkgnames]: https://go.dev/blog/package-names
[eg-names]: https://go.dev/doc/effective_go#package-names
[crc-pkg]: https://go.dev/wiki/CodeReviewComments#package-names
[gbp-size]: https://google.github.io/styleguide/go/best-practices#package-size
[gbp-util]: https://google.github.io/styleguide/go/best-practices#util-packages
[gbp-cli]: https://google.github.io/styleguide/go/best-practices#complex-command-line-interfaces
[gguide]: https://google.github.io/styleguide/go/guide#style-principles
[psl]: https://github.com/golang-standards/project-layout
[rsc117]: https://github.com/golang-standards/project-layout/issues/117
[rsc117b]: https://github.com/golang-standards/project-layout/issues/117#issuecomment-828503689

## 2. Feature-first versus layer-first

| Author, source | Position |
|---|---|
| Ben Johnson, [Standard Package Layout][bj-spl] (2016-08-10) | Rejects grouping by function, because of names like `controller.UserController` and because "Your different functional types may need to reference each other". Also rejects grouping by module, because of "terrible names like users.User" and "the same issue of circular dependencies". His four tenets are: "Root package is for domain types", "Group subpackages by dependency", "Use a shared mock subpackage", and "Main package ties together dependencies". He also writes: "The root package should not depend on any other package in your application!" and "subpackages exist as an adapter between your domain and your implementation" (for example, `postgres`). |
| Ben Johnson, [Packages as layers, not groups][bj-layers] (2021-01-12) | "they're not groups—they're layers." "Package dependencies can only go one way." "splitting out into more and more packages only pushes the problem down the road." The domain package "specifies not just the data structures but also the interface contracts". |
| Bill Kennedy, [Package Oriented Design][wk-pod] (2017-02-24) | An application has `cmd/`, `internal/` and `vendor/`. Its `internal/` packages are domain packages (attachments, locations, orders, registrations), and `internal/platform/` holds the foundations (crypto, mongo). "The four root level packages are not allowed to import each other." "Question imports to others packages at the same level. [...] If reasonable, move the package inside the source tree for the package that wants to import it. Use the source tree to show the dependency relationships." |
| Bill Kennedy, [Design Philosophy On Packaging][wk-phil] (2017-02-20) | "To be purposeful, packages must provide, not contain". "Classic examples of packages that contain are `util`, `common` and `helpers`." |
| Peter Bourgon, [Go best practices, six years in][pb-2016] (QCon London 2016) | "Put library code under a pkg/ subdirectory. Put binaries under a cmd/ subdirectory." "Only func main has the right to decide which flags are available to the user." "Make dependencies explicit!" "Use many small interfaces to model dependencies." |
| Peter Bourgon, [Go for Industrial Programming][pb-2018] (GopherCon EU 2018) | Packages should "orient them around the business domain, rather than around accidents of implementation": "package user, yes; package models, no." "start out as a few files in package main", and "only opt-in to a bit of structure once you feel the need, concretely". "interfaces are consumer contracts, not producer (implementor) contracts". "No package level variables", "No func init". `pkg/` serves only to isolate Go code in repos that are mostly not Go. |
| Kat Zien, [How do you structure your apps?][kz-slides] (GopherCon, Denver, 2018-08-28; [video][kz-video]) | The slides survey a flat structure, grouping by function, grouping by module, grouping by context (DDD), and hexagonal ("Dependencies only point inwards"). The summary slide says "Group by context, not generic functionality.", "Main package initialises and ties everything together." and "Avoid global scope and init()." On names: "communicate what they provide, as opposed to what they contain". On tests: "Keep the _test.go files next to the main files." The talk recommended `cmd`/`pkg`; her [later repository][kz-new] says "I don't use these by default anymore", because "they make the structure more complicated without bringing much benefit". **Not verified:** the spoken pros and cons in the video; I read only the slides. |

**Tradeoffs, as the sources state them.**

Layer-first packages (handlers, models, storage) stutter and must import each other. Feature-first packages read well, but risk names like `users.User` and cross-feature cycles ([Johnson][bj-spl]). Bourgon, Zien and Kennedy all group by domain; Kennedy questions any import between packages at the same level.

**Avoiding import cycles.**

1. The language forbids cycles: "It is illegal for a package to import itself, directly or indirectly" ([spec][spec-import]).
2. Shared base packages sit below the features: Johnson's domain root depends on nothing, and Kennedy uses `internal/platform/`. Kennedy also moves a package "inside the source tree" of its only importer.
3. Interfaces live at the consumer: "Go interfaces generally belong in the package that uses values of the interface type" ([CRC][crc-iface]). Bourgon says the same.
4. `main` wires the concrete types ([Johnson][bj-spl], [Zien][kz-slides]).
5. A caveat on interfaces: "Introducing interfaces to break dependency cycles is often a signal of improperly structured packages. Consolidated packages are often preferred over too many too small packages that fail to stand on their own." ([Google][gbp-iface].)
6. When only the tests would form a cycle, an external `foo_test` package breaks it ([CRC, Import Dot][crc-dot]).

[bj-spl]: https://www.gobeyond.dev/standard-package-layout/
[bj-layers]: https://www.gobeyond.dev/packages-as-layers/
[wk-pod]: https://www.ardanlabs.com/blog/2017/02/package-oriented-design.html
[wk-phil]: https://www.ardanlabs.com/blog/2017/02/design-philosophy-on-packaging.html
[pb-2016]: https://peter.bourgon.org/go-best-practices-2016/
[pb-2018]: https://peter.bourgon.org/go-for-industrial-programming/
[kz-slides]: https://github.com/katzien/talks/blob/master/how-do-you-structure-your-apps/gophercondenver-2018-08-28/slides.pdf
[kz-video]: https://www.youtube.com/watch?v=oL6JBUk6tj0
[kz-new]: https://github.com/katzien/app-structure-examples
[spec-import]: https://go.dev/ref/spec#Import_declarations
[crc-iface]: https://go.dev/wiki/CodeReviewComments#interfaces
[gbp-iface]: https://google.github.io/styleguide/go/best-practices#interfaces
[crc-dot]: https://go.dev/wiki/CodeReviewComments#import-dot

## 3. File and function size

**No official numeric limit exists.**

- File size is "flexible", as quoted in section 1 ([Google][gbp-size]).
- "There is no rigid line length limit in Go code, but avoid uncomfortably long lines." ([CRC][crc-line].)
- "There is no fixed line length for Go source code. If a line feels too long, prefer refactoring instead of splitting it." ([Google][gguide-line].)

**Linter defaults.** golangci-lint v2.16.0 is the latest release. The table takes its values from [`.golangci.reference.yml`][gl-ref] and the [settings docs][gl-conf] for golangci-lint, and from [RULES_DESCRIPTIONS.md][revive-rules] for revive.

| Check | Setting | Default |
|---|---|---|
| `funlen` | `lines` / `statements` / `ignore-comments` | 60 / 40 / true |
| `gocognit` | `min-complexity` | 30 ("but we recommend 10-20") |
| `gocyclo` | `min-complexity` | 30 ("but we recommend 10-20") |
| `cyclop` | `max-complexity` / `package-average` | 10 / 0.0 (average check off) |
| `nestif` | `min-complexity` | 5 |
| `maintidx` | `under` | 20 |
| `lll` | `line-length` | 120 |
| revive `file-length-limit` | `max` / `skip-comments` / `skip-blank-lines` | 0 (off) / false / false |
| revive `function-length` | statements, lines | 50, 75 |
| revive `cognitive-complexity` | max | 7 |
| revive `cyclomatic` | max | 10 |
| revive `max-public-structs` | max | 5. Its text says "Packages declaring too many public structs", but it "warns on files". |
| revive `argument-limit` / `function-result-limit` | max | 8 / 3 |
| revive `max-control-nesting` / `line-length-limit` | max | 5 / 80 |

**Traps.**

- golangci-lint v2 enables only the `standard` set by default: errcheck, govet, ineffassign, staticcheck and unused. None of the size linters is in it ([source][gl-std]).
- revive's own default rule set has no size rules either ([defaults.toml][revive-defaults]). In golangci-lint, "if you explicitly define or configure a rule, the default rules will be disabled", unless `enable-default-rules: true` ([reference][gl-ref]). A revive rule skips tests with `exclude: ["TEST"]` ([README][revive-readme]).
- depguard with no rules allows only the standard library: "Default (applies if no custom rules are defined): Only allow $gostd in all files." ([reference][gl-ref].)

[crc-line]: https://go.dev/wiki/CodeReviewComments#line-length
[gguide-line]: https://google.github.io/styleguide/go/guide#line-length
[gl-ref]: https://github.com/golangci/golangci-lint/blob/main/.golangci.reference.yml
[gl-conf]: https://golangci-lint.run/docs/linters/configuration/
[gl-std]: https://github.com/golangci/golangci-lint/blob/main/pkg/lint/lintersdb/builder_linter.go
[revive-rules]: https://github.com/revive-lint/revive/blob/master/RULES_DESCRIPTIONS.md
[revive-defaults]: https://github.com/revive-lint/revive/blob/master/defaults.toml
[revive-readme]: https://github.com/revive-lint/revive#rule-level-file-excludes

## 4. Code style rules

**Naming.**

- Package names "must be concise and use only lowercase letters and numbers". Avoid names "likely to be shadowed by commonly used local variable names" ([Google][gd-pkg]).
- Names should not repeat the package: "name the type File, which clients will write as chubby.File" ([CRC][crc-pkg]).
- Receivers: "often a one or two letter abbreviation of its type suffices [...] Don't use generic names such as "me", "this" or "self"" ([CRC][crc-recv]). Google adds: "Applied consistently to every receiver for that type" ([Google][gd-recv]).
- Initialisms keep one case: `URL` or `url`, "never as "Url"" ([CRC][crc-init]).
- Getters: the getter for `owner` is `Owner`, "not `GetOwner`" ([Effective Go][eg-getters]). "Function and method names should not use a `Get` or `get` prefix" ([Google][gd-getters]).
- Multiword names use `MixedCaps` ([Effective Go][eg-mixed]). One-method interfaces take an "-er suffix" ([Effective Go][eg-ifnames]).
- Variables: "the further from its declaration that a name is used, the more descriptive the name must be" ([CRC][crc-vars]).

**Errors.**

- `%w`: "the error returned by `fmt.Errorf` will have an `Unwrap` method returning the argument of `%w`". "The `errors.Is` function compares an error to a value." "The `As` function tests whether an error is a specific type." ([Go blog, 2019][blog-errors].)
- Go 1.26 added `errors.AsType[E error](err error) (E, bool)`, and the docs say "For most uses, prefer AsType." `errors.Join` has existed since Go 1.20 ([errors package][errors-pkg]).
- Whether to wrap: "Wrap an error to expose it to callers." "Do not wrap an error when doing so would expose implementation details." "wrapping an error makes that error part of your API." ([Go blog][blog-errors].)
- Sentinels versus types: a package "should describe what properties of those errors programmers may rely on", and can return "a sentinel value, a specific type, or a value which can be examined with a predicate function" ([Go blog][blog-errors]). The simplest form is "unparameterized global values"; data callers need "should ideally be presented structurally" (`os.PathError`). "Do not attempt to distinguish errors based on their string form." ([Google][gbp-errstruct].)
- Annotation: "encode the action that failed, with contextual information, without stop words", such as "failed to". "Don't add an annotation if its sole purpose is to indicate a failure". Use `%v` instead of `%w` at "system boundaries" ([Google][gbp-errinfo]). "Prefer to place `%w` at the end of an error string", as `[...]: %w`; a wrapped sentinel may go first ([Google][gbp-w]).
- Format: "Error strings should not be capitalized (unless beginning with proper nouns or acronyms) or end with punctuation" ([CRC][crc-err]). They "should identify their origin", for example "image: unknown format" ([Effective Go][eg-errors]).
- Handling: "Do not discard errors using `_` variables" ([CRC][crc-handle]). "keep the normal code path at a minimal indentation" ([CRC][crc-indent]).

**Doc comments** ([go.dev/doc/comment][doccomment]).

- "Every exported (capitalized) name should have a doc comment." Code Review Comments adds "non-trivial unexported type or function declarations" ([CRC][crc-doc]).
- Package: "the first sentence begins with "Package "", and only one file holds it. A command's doc "begins with the name of the program itself".
- Funcs: "explain what the function returns or, for functions called for side effects, what it does"; a boolean function "reports whether"; no "internal details such as the algorithm". Types: "explain what each instance of that type represents or provides".
- Markup: `[Name]` doc links, `# ` headings, and `Deprecated:` paragraphs. gofmt reformats doc comments.

**Interfaces.**

- "The implementing package should return concrete (usually pointer or struct) types". "Do not define interfaces before they are used". "Do not define interfaces on the implementor side of an API "for mocking"" ([CRC][crc-iface]).
- "Avoid creating interfaces until a real need exists." "The consumer of the interface should define it [...] The producer package may export the interface if the interface is the product (a common protocol)". "Functions should take interfaces as arguments but return concrete types (GoTip #49: Accept Interfaces, Return Concrete Types)", with exceptions such as `error` ([Google][gd-iface]).
- Effective Go gives a counterpoint: a type that only implements an interface need not be exported, and then "the constructor should return an interface value" ([Effective Go][eg-generality]).
- **Not verified:** that the phrase "accept interfaces, return structs" comes from Jack Lindamood.

**Context, imports, global state.**

- Context: "Do not store Contexts inside a struct type; instead, pass a Context explicitly to each function that needs it. [...] The Context should be the first parameter, typically named ctx". "Do not pass a nil Context". Values are "only for request-scoped data" ([context][ctx-pkg]). "cobra command functions should use `cmd.Context()`" ([Google][gbp-cli]).
- Imports: "Imports are organized in groups, with blank lines between them. The standard library packages are always in the first group." "goimports will do this for you." Blank imports belong only in `main` or tests ([CRC][crc-imports]).
- goimports `-local`: "put imports beginning with this string after 3rd-party packages" ([goimports][goimports]).
- Global state: "Libraries should not force their clients to use APIs that rely on global state." ([Google][gbp-global].)

[gd-pkg]: https://google.github.io/styleguide/go/decisions#package-names
[crc-recv]: https://go.dev/wiki/CodeReviewComments#receiver-names
[gd-recv]: https://google.github.io/styleguide/go/decisions#receiver-names
[crc-init]: https://go.dev/wiki/CodeReviewComments#initialisms
[eg-getters]: https://go.dev/doc/effective_go#Getters
[gd-getters]: https://google.github.io/styleguide/go/decisions#getters
[eg-mixed]: https://go.dev/doc/effective_go#mixed-caps
[eg-ifnames]: https://go.dev/doc/effective_go#interface-names
[crc-vars]: https://go.dev/wiki/CodeReviewComments#variable-names
[blog-errors]: https://go.dev/blog/go1.13-errors
[errors-pkg]: https://pkg.go.dev/errors
[gbp-errstruct]: https://google.github.io/styleguide/go/best-practices#error-structure
[gbp-errinfo]: https://google.github.io/styleguide/go/best-practices#adding-information-to-errors
[gbp-w]: https://google.github.io/styleguide/go/best-practices#placement-of-w-in-errors
[crc-err]: https://go.dev/wiki/CodeReviewComments#error-strings
[eg-errors]: https://go.dev/doc/effective_go#errors
[crc-handle]: https://go.dev/wiki/CodeReviewComments#handle-errors
[crc-indent]: https://go.dev/wiki/CodeReviewComments#indent-error-flow
[doccomment]: https://go.dev/doc/comment
[crc-doc]: https://go.dev/wiki/CodeReviewComments#doc-comments
[gd-iface]: https://google.github.io/styleguide/go/decisions#interfaces
[eg-generality]: https://go.dev/doc/effective_go#generality
[ctx-pkg]: https://pkg.go.dev/context
[crc-imports]: https://go.dev/wiki/CodeReviewComments#imports
[goimports]: https://pkg.go.dev/golang.org/x/tools/cmd/goimports
[gbp-global]: https://google.github.io/styleguide/go/best-practices#global-state

## 5. Testing conventions

**Table-driven tests.**

- "Each table entry is a complete test case with inputs and expected results". The per-case copy of the loop variable is needed only before Go 1.22 ([wiki][wiki-tdt]).
- "Use table-driven tests when many different test cases can be tested using similar testing logic." "If test cases have different logic but identical setup", write separate tests instead. "Do not use the index of the test in the test table as a substitute for naming your tests or printing the inputs." ([Google][gd-tdt].)

**Subtests.**

- `t.Run` arrived in Go 1.7 ([testing][t-run]). "Both subtests and sub-benchmarks can be singled out on the command line using the -run or -bench flag." "Subtests allow fine-grained control over parallelism." ([Go blog][blog-subtests].)
- Subtest names work "like a function identifier", and "Slash characters are particularly unfriendly" ([Google][gd-subtest]).

**Failures.**

- Print the actual value before the expected one: "`YourFunc(%v) = %v, want %v`" ([Google][gd-gotwant]). "Tests should fail with helpful messages saying what was wrong, with what inputs" ([CRC][crc-tests]).
- Helpers call `t.Helper` "to attribute failures in the test helper to the line where the helper is called" ([Google][gd-helpers]).
- Google bans assertion libraries in its own codebase and prefers `cmp` ([Google][gd-testing]).

**Files and packages.**

- testdata: "The go tool will ignore a directory named "testdata", making it available to hold ancillary data needed by the tests." ([go test][gotest].)
- Internal versus external test packages: a test "can be in the same package as the one being tested, or in a corresponding package with the suffix "_test"". The external form "is known as "black box" testing" ([testing][testing-pkg]). Google gives the cases for each ([Google][gd-testpkg]).
- Golden files have no official guide. Go's own `gofmt_test.go` declares `flag.Bool("update", false, "update .golden files")` and compares against `testdata/*.golden` ([source][gofmt-test]). Charm's `golden` package uses the same flag and writes `testdata/<TestName>.golden` ([source][golden-x]).
- `export_test.go` has no official guide (**not verified** in any doc). The standard library uses it: `net/http/export_test.go` is a "Bridge package to expose http internals to tests in the http_test package" ([source][http-export]).

**Test environment.**

- `t.TempDir` (Go 1.15): the directory "is automatically removed when the test and all its subtests complete" ([testing][t-tempdir]).
- `t.Setenv` (Go 1.17): "Because Setenv affects the whole process, it cannot be used in parallel tests or tests with parallel ancestors." ([testing][t-setenv].) `t.Chdir` (Go 1.24) has the same limit ([testing][t-chdir]).
- `t.Context` (Go 1.24) is "canceled just before Cleanup-registered functions are called" ([testing][t-context]).
- The golangci-lint linters `usetesting`, `thelper` and `testpackage` check these habits ([linters][gl-list]).

[wiki-tdt]: https://go.dev/wiki/TableDrivenTests
[gd-tdt]: https://google.github.io/styleguide/go/decisions#table-driven-tests
[t-run]: https://pkg.go.dev/testing#T.Run
[blog-subtests]: https://go.dev/blog/subtests
[gd-subtest]: https://google.github.io/styleguide/go/decisions#subtest-names
[gd-gotwant]: https://google.github.io/styleguide/go/decisions#got-before-want
[crc-tests]: https://go.dev/wiki/CodeReviewComments#useful-test-failures
[gd-helpers]: https://google.github.io/styleguide/go/decisions#test-helpers
[gd-testing]: https://google.github.io/styleguide/go/decisions#use-package-testing
[gotest]: https://pkg.go.dev/cmd/go#hdr-Test_packages
[testing-pkg]: https://pkg.go.dev/testing
[gd-testpkg]: https://google.github.io/styleguide/go/decisions#test-package
[gofmt-test]: https://github.com/golang/go/blob/master/src/cmd/gofmt/gofmt_test.go
[golden-x]: https://github.com/charmbracelet/x/blob/main/exp/golden/golden.go
[http-export]: https://github.com/golang/go/blob/master/src/net/http/export_test.go
[t-tempdir]: https://pkg.go.dev/testing#T.TempDir
[t-setenv]: https://pkg.go.dev/testing#T.Setenv
[t-chdir]: https://pkg.go.dev/testing#T.Chdir
[t-context]: https://pkg.go.dev/testing#T.Context
[gl-list]: https://golangci-lint.run/docs/linters/

## 6. Cobra and Bubble Tea

**Cobra** (v1.10.2; cobra-cli v1.3.0).

- The [user guide][cobra-ug] shows `appName/cmd/*.go` plus `main.go`: "typically the main.go file is very bare. It serves one purpose: initializing Cobra." "Additional commands can be defined and typically are each given their own file inside of the cmd/ directory."
- Subcommands: "In some cases, especially in larger applications, each subcommand may be defined in its own go package. The suggested approach is for the parent command to use `AddCommand` to add its most immediate subcommands", which "ensures the subcommands are always included at compile time while avoiding cyclic references." `RunE` returns errors.
- [cobra-cli][cobra-cli]: `cobra-cli init` writes `main.go` and `cmd/root.go`. `cobra-cli add serve` and `cobra-cli add create -p 'configCmd'` give a flat `cmd/` with config.go, create.go, serve.go and root.go. "By default `cobra-cli` will append `Cmd` to the name provided".
- The cobra-cli [templates][cobra-tpl] declare package-level `var rootCmd = &cobra.Command{...}` and register children in `func init()`. That pattern conflicts with the advice against globals and `init` from Bourgon, Zien and Google (sections 2 and 4).
- `Command` has `ExecuteContext`, `Context()`, `SetOut`/`SetErr`, `SilenceErrors` and `SilenceUsage` ([command.go][cobra-cmd]).

**Bubble Tea** (v2.3.0, `charm.land/bubbletea/v2`).

- "Package tea provides a framework for building rich terminal user interfaces based on the paradigms of The Elm Architecture." The `Model` interface is `Init() Cmd`, `Update(Msg) (Model, Cmd)`, `View() View`, and "The view is rendered after every Update." ([package docs][bt-pkg].)
- "Cmd is an IO operation that returns a message when it's complete." "there's almost never a reason to use a command to send a message to another part of your program." `Batch` runs commands "concurrently with no ordering guarantees", while `Sequence` runs them "one at a time, in order" ([package docs][bt-pkg]).
- From the [commands tutorial][bt-cmds]: "reading from the disk, and network stuff are all I/O and should be run through commands." "Internally, `Cmd`s run asynchronously in a goroutine."
- **File split:** the docs prescribe none. Of the 66 [examples][bt-ex], 61 are one `main.go`. The other five split by concern, not by Init, Update and View: `list-fancy` has `delegate.go` and `randomitems.go`, and `progress-download` has `tui.go`. I counted the GitHub tree on 2026-12-09.
- **Composition** ([composable-views][bt-cv]): the parent struct holds `timer timer.Model`, `spinner spinner.Model` and a `state` for focus. `Update` sends key messages only to the focused child, and always sends each child its own tick message (`m.spinner, cmd = m.spinner.Update(msg)`). It returns `tea.Batch(cmds...)`. `View` joins the children's `View()` strings with `lipgloss.JoinHorizontal` and wraps them in `tea.NewView`.
- Bubbles components are not `tea.Model`. For example, `table.Model` has `Update(tea.Msg) (Model, tea.Cmd)` and `View() string` ([table.go][bubbles-table]), so the parent assigns the result back without a type assertion.
- teatest v2: "You can update the golden files by running your tests with the -update flag" ([teatest.go][teatest]). **Not verified:** that it works with bubbletea v2.3.0, since its `go.mod` pins v2.0.0-rc.1.

[cobra-ug]: https://github.com/spf13/cobra/blob/main/site/content/user_guide.md
[cobra-cli]: https://github.com/spf13/cobra-cli/blob/main/README.md
[cobra-tpl]: https://github.com/spf13/cobra-cli/blob/main/tpl/main.go
[cobra-cmd]: https://github.com/spf13/cobra/blob/main/command.go
[bt-pkg]: https://pkg.go.dev/charm.land/bubbletea/v2
[bt-cmds]: https://github.com/charmbracelet/bubbletea/blob/main/tutorials/commands/README.md
[bt-ex]: https://github.com/charmbracelet/bubbletea/tree/main/examples
[bt-cv]: https://github.com/charmbracelet/bubbletea/blob/main/examples/composable-views/main.go
[bubbles-table]: https://github.com/charmbracelet/bubbles/blob/main/table/table.go
[teatest]: https://github.com/charmbracelet/x/blob/main/exp/teatest/v2/teatest.go

## 7. Recommendations for phpv

*Proposals by the author of this file, not sourced facts. Each one says which finding it rests on.*

*Outcome: the spec's D11 took the feature-first direction with other names and placements. `phpconfig` became `phpini`, `store` became `home`, `release` became `phpbuild`, and `phpinfo` became `phpexec`. There are no `cli` or `tui` packages: each feature holds its own commands, and the screen is `phpini/screen`. The `go-architecture` skill holds the result.*

### 7.1 Package tree: features on top of shared base packages

The spec's `core` is one use-case layer for every command. Splitting it by feature follows Bourgon, Zien and Kennedy. The spec's rule "core knows nothing about terminals" then applies to every feature package. This changes the spec's Architecture section, and the owner decides.

```text
cmd/phpv/main.go     wiring only: builds concrete deps, calls cli.Execute(ctx)
internal/
  versions/          feature: install, update, use, uninstall, list, current, setup
  phpconfig/         feature: ext and ini use cases, sync, and one Apply(changes) path (check, then regenerate)
  composer/          feature: phar, launcher, update; ext-* read from composer.json and composer.lock
  doctor/            feature: the doctor checks
  selfupdate/        feature: self-update
  iniconf/           base: layer files: parse, line editor, merge, render, hash
  release/           base: downloads.php.net index, checksums
  store/             base: PHPV_HOME paths, lock, atomic write, staging
  phpinfo/           base: runs php.exe (ini_get_all, -m, startup check)
  platform/          base: junction, PATH, VC++ runtime, PE (*_windows.go / *_other.go)
  i18n/              base: message catalogs
  cli/               adapter: cobra commands, text and --json output
  tui/               adapter: Bubble Tea config screen
```

`phpconfig` is a placeholder name. `config` alone would be shadowed by local variables ([Google][gd-pkg]).

**Import direction.** Write these rules in the skill and enforce them with depguard (see 7.3).

1. Base packages import only the standard library, third-party modules and lower base packages: `store` may import `platform`. They never import a feature or an adapter.
2. Features import base packages. A feature imports another feature only along these edges: `phpconfig → composer` (sync) and `doctor → versions, phpconfig, composer`. No feature imports cobra, Bubble Tea or Lip Gloss.
3. `cli` imports features, `i18n` and `tui`, because `phpv` with no arguments opens the screen. `tui` imports features and `i18n`, never `cli`.
4. `cli` handles every cross-feature flow, for example offering Composer after `versions.Install`. That keeps features from calling each other ([Kennedy][wk-pod]).
5. Interfaces live at the consumer and stay unexported. For example, `versions` declares the few `release` methods it calls, and base packages return concrete types ([CRC][crc-iface], [Google][gd-iface]). Keeping the spec's exported `release.Source` is also defensible, because Google allows a producer interface "if the interface is the product".

### 7.2 File splitting

1. **One use case or concern per file,** named for it: `versions/install.go`, `phpconfig/apply.go`. The test sits next to it: `install_test.go`.
2. **The package's main type and constructor** go in `<pkg>.go`, together with the package doc comment, or in `doc.go` when the doc is long ([Google][gbp-size]).
3. **Errors** of a package go in `errors.go`: sentinels for conditions, types when callers need data ([Google][gbp-errstruct]).
4. **OS code** splits by filename suffix: `junction_windows.go` and `junction_other.go` with `//go:build !windows`. The suffix is an implicit constraint ([go command][buildc]).
5. **cli:**
   - `root.go` holds the root command, global flags and `Execute`, plus one file per top-level command (`install.go`, `ext.go`, `ini.go`, ...), as cobra does ([cobra][cobra-ug]). `output.go` holds the text and `--json` printers; `exit.go` holds exit codes and the `phpv: <what>. <what to do>.` format.
   - Build commands with constructors (`newExtCmd(deps) *cobra.Command`), not the cobra-cli package variables and `init()` ([Bourgon][pb-2018], [Google][gbp-global]). Pass `cmd.Context()` down.
6. **tui:**
   - `model.go` holds the state, `New` and `Init`; `update.go` holds `Update` and key routing; `view.go` holds `View`; `keys.go`, `styles.go` and `msgs.go` hold the key map, the Lip Gloss styles, and the `Msg` types with their `Cmd` constructors.
   - Each tab is a child model in its own file (`exttab.go`, `settingstab.go`). The parent sends messages to the focused child and batches commands, as in composable-views ([example][bt-cv]). All I/O runs as `Cmd`s that call the features ([tutorial][bt-cmds]).
7. **No `util`, `common`, `helpers`, `misc`, `types` or `models`,** as a package or as a file name. Name each by what it provides ([Kennedy][wk-phil]). The rule for file names is my extension.
8. **When to split.** Split a file when it passes the limit or its name no longer covers its contents. Split a package when its doc comment needs "and" for unrelated jobs. Merge two packages when a caller must import both to use either ([Google][gbp-size]).

### 7.3 Size limits and the linter settings that enforce them

| Limit | Value | Enforced by |
|---|---|---|
| Lines of code per non-test file | 400, without comments and blank lines | revive `file-length-limit`, excluding `TEST` |
| Lines / statements per function | 60 / 40, the defaults | `funlen`, skipped in `_test.go` |
| Cognitive complexity | 15, within the "10-20" golangci-lint suggests | `gocognit` |
| Cyclomatic complexity | 10, the default | `cyclop` (gocyclo would duplicate it) |
| Nested `if` complexity | 4 | `nestif` |
| Public structs per file | 5, the default | revive `max-public-structs` |
| Parameters / results | 5 / 3 | revive `argument-limit` / `function-result-limit` |
| Line length | none (Go sets none) | gofmt + goimports only |

There is no linter for package size. As a heuristic, a package with more than about 15 files or 2,000 lines of code gets the Google coupling test.

```yaml
version: "2"
linters:
  enable: [funlen, gocognit, cyclop, nestif, revive, depguard, errorlint,
           gochecknoglobals, gochecknoinits, usetesting, thelper]
  settings:
    funlen: { lines: 60, statements: 40, ignore-comments: true }
    gocognit: { min-complexity: 15 }
    cyclop: { max-complexity: 10 }
    nestif: { min-complexity: 4 }
    revive:
      enable-default-rules: true   # keep golint-style naming, error-strings, exported, package-comments
      rules:
        - { name: file-length-limit, exclude: ["TEST"],
            arguments: [{ max: 400, skip-comments: true, skip-blank-lines: true }] }
        - { name: max-public-structs, arguments: [5] }
        - { name: argument-limit, arguments: [5] }
        - { name: function-result-limit, arguments: [3] }
    depguard:
      rules:
        features-and-base:   # globs to be confirmed on a first run
          files: ["**/internal/versions/**", "**/internal/phpconfig/**", "**/internal/composer/**",
                  "**/internal/iniconf/**", "**/internal/store/**", "**/internal/release/**"]
          deny:
            - { pkg: github.com/joalvm/phpv/internal/cli, desc: "features never import adapters" }
            - { pkg: github.com/joalvm/phpv/internal/tui, desc: "features never import adapters" }
            - { pkg: github.com/spf13/cobra, desc: "terminal code stays in cli" }
            - { pkg: charm.land/bubbletea/v2, desc: "terminal code stays in tui" }
        tui:
          files: ["**/internal/tui/**"]
          deny: [{ pkg: github.com/joalvm/phpv/internal/cli, desc: "tui never imports cli" }]
  exclusions:
    rules:
      - { path: _test\.go, linters: [funlen, gocognit, cyclop, gochecknoglobals] }
formatters:
  enable: [gofmt, goimports]
  settings:
    goimports: { local-prefixes: [github.com/joalvm/phpv] }
```

- **Not verified:** this config has not been run against golangci-lint v2.16.0 (depguard globs, flow-style revive rules, exclusion paths). Run `golangci-lint config verify` and one lint pass first. The depguard sample covers only the adapter direction; add rules for base → feature.
- `errorlint`'s `errorf` check wants `%w` in every `fmt.Errorf`, which conflicts with Google's `%v` at boundaries: set `errorf: false` if phpv hides internal errors on purpose. `gochecknoglobals` will flag the i18n catalog maps: build them in a function, or exclude `internal/i18n`.
- The rules on errors, doc comments, naming, context and tests in sections 4 and 5 can go into the code-style skill as written.

[buildc]: https://pkg.go.dev/cmd/go#hdr-Build_constraints

## 8. Rules from a TypeScript codebase, weighed against Go

The owner's TypeScript projects enforce a strict code style through a skill and custom ESLint rules. Each rule was weighed against the findings above before it entered the `go-code-style` and `go-architecture` skills. Verdicts are the owner's decisions of 2026-12-09; the reasons cite this file's sources.

| Rule in TypeScript | Verdict for phpv | Reason |
|---|---|---|
| One file, one idea: the name describes everything the file holds | Adopted | Google: "files should be focused enough that a maintainer can tell which file contains something" ([best practices][gbp-size]). |
| Each error class alone in its own file | Not adopted | Google warns against "many tiny files" ([best practices][gbp-size]), and the standard library groups a package's errors, as in [`os/error.go`][os-error]. A package's error contract lives in `errors.go`. |
| No category file names (`utils`, `helpers`, `types`, `constants`, `errors`) | Adopted, except `errors.go` | Official for package names ([Package names][pkgnames], [CRC][crc-pkg], [Google][gbp-util]); extended to files, with `errors.go` kept for the reason above. |
| No role folders (`models`, `interfaces`, `schemas`) | Adopted | In Go a folder is a package, and these names are banned by [CRC][crc-pkg]. |
| 200 lines of code per file, 250 in tests | Adapted: 300 and 400 | No official number exists ([Google][gbp-size]). Go's error checks add lines that TypeScript does not pay, and a ceiling too low pushes toward the many tiny files Google warns about. |
| A helper with one consumer lives in that consumer's file | Adopted | Google: the standard library groups "related code by file" ([best practices][gbp-size]). |
| Export only what is used outside the file | Adopted, per package | Go exports per package. `unused` covers unexported code; [deadcode][deadcode] covers the rest. |
| Declarations first, then guards, work and result | Adapted: guards first, declarations at first use | Go declares a variable where it is needed, in the narrowest scope (`if err := f(); err != nil`), and "the further from its declaration that a name is used, the more descriptive the name must be" ([CRC][crc-vars]). Guards and minimal indentation are Go's own rule ([CRC][crc-indent]). |
| Blank lines around every block, enforced by the linter | Kept as advice, not linted | Go sets no blank-line rule. The linters that enforce one fight the `if err != nil` idiom. |
| No `else` after `return` | Adopted | [CRC, indent error flow][crc-indent]; revive `indent-error-flow`. |
| No `else if` ladder | Adapted: a `switch` | Effective Go calls a `switch` the idiomatic form of an if-else-if-else chain ([Effective Go][eg-switch]). |
| What differs by kind comes from a table, never a `switch` | Adapted | A table when the set grows with features; a `switch` over a small fixed set, checked by `exhaustive`, because `switch` is idiomatic Go ([Effective Go][eg-switch]). |
| Nesting depth 2 | Adapted: 3 | Error checks inside loops, and `for` with `select`, add a level in idiomatic Go. Section 7 proposed `nestif` 4. |
| Complexity 10 | Adopted | `cyclop` default ([reference][gl-ref]). |
| 20 statements per function | Adapted: 30 statements, 50 lines | Each `if err != nil { return … }` costs two statements. |
| 4 parameters | Adapted: 5 | `ctx` takes the first parameter by convention ([context][ctx-pkg]). |
| A positional boolean becomes an options object | Adopted | Options struct; revive `flag-parameter`. |
| No `as`, no `!`, no `any` | Adapted | Two-value type assertions, because a failed single-value assertion panics; `any` only at boundaries. |
| Explicit comparisons, no truthiness | Not needed | Go has no truthiness; the compiler already requires explicit comparisons. |
| Named errors with fields; across a boundary only `{ code, message }` | Adopted | Messages are translated, so `--json` errors carry a stable `code` for scripts. |
| Nothing swallowed in silence | Adopted | [CRC, handle errors][crc-handle]; `errcheck`. |
| Comments explain why; a doc line on every export | Adopted | [Doc comments][doccomment], [CRC][crc-doc]. |
| No `TODO` comments: pending work goes to the plan | Adopted | A choice of the plan workflow, not a Go rule; `godox` enforces it. |
| Implement instead of patching; abstraction arrives with the second case | Adopted | Google: "Avoid creating interfaces until a real need exists" ([decisions][gd-iface]). |
| Duplicated code, 70 tokens | Adapted: `dupl` at its default, outside tests | "A little copying is better than a little dependency" ([Go proverbs][proverbs]); table-driven tests repeat on purpose. The default threshold is 150 tokens ([reference][gl-ref]). |
| Unused files, exports and dependencies (knip) | Adopted | [deadcode][deadcode] and `unused`. |
| Dependency rules (dependency-cruiser) | Adopted | depguard, as in section 7.3. |
| Dangerous APIs banned with a written reason (`eval`) | Adapted | `os/exec`, `net/http`, Windows calls, printing and `os.Exit` each get one home, through depguard and forbidigo. |
| A disable comment needs a reason | Adopted | `nolintlint`. |
| 150-character line limit | Not adopted | Go sets no line length limit ([CRC][crc-line], [Google][gguide-line]). |
| Named exports, `import type`, `.js` extensions, function declarations, React rules | Not applicable | TypeScript and React only. |

[os-error]: https://github.com/golang/go/blob/master/src/os/error.go
[deadcode]: https://go.dev/blog/deadcode
[eg-switch]: https://go.dev/doc/effective_go#switch
[proverbs]: https://go-proverbs.github.io/
