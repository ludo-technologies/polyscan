# polyscan analyze

Runs the full analysis and produces a report. This is the command you reach for when you want to understand a codebase.

```bash
polyscan analyze [path...]
```

`analyze` always exits with code 0 when the analysis itself succeeds, no matter how poor the results are. To fail a pipeline on the results, use [`check`](check.md).

## Synopsis

```bash
polyscan analyze .                                       # All analyses, HTML report
polyscan analyze --select complexity,deadcode src/       # Two analyses only
polyscan analyze --format json src/                      # JSON to standard output
polyscan analyze --format text src/                      # Text to standard output
polyscan analyze --no-open src/                          # HTML report, no browser
polyscan analyze -o reports/quality.html src/            # Custom output path
polyscan analyze --min-complexity 10 .                   # List only functions at or above 10
polyscan analyze --medium-threshold 15 .                 # Count a function above 15 as high risk
polyscan analyze --clone-threshold 0.9 .                 # Report only clones at or above 90% similarity
polyscan analyze --min-severity warning src/             # Leave info-level dead code out of the list
polyscan analyze --exclude 'src/generated/**' .          # Leave a directory out of every analysis
polyscan analyze --include-tests .                       # Complexity and dead code of test code too
polyscan analyze --include-generated .                   # Analyze files with a generated-code header too
polyscan analyze --verbose .                             # Log the configuration, the files and the time of each analysis
polyscan analyze -c ci.polyscan.toml .                   # Read the settings from a named file
polyscan analyze src/ test/ scripts/build.ts             # Several paths at once
```

## Flags

| Flag | Short | Default | Description |
| --- | --- | --- | --- |
| `--select` | `-s` | `complexity,deadcode,clone,cbo,lcom,deps` | Comma-separated list of analyses to run. `deps` applies to Go, Rust, Java and JavaScript/TypeScript; `cbo` to Go, Rust, Java and JavaScript/TypeScript; `lcom` to Go, Rust and Java; `deadcode` to JavaScript/TypeScript only |
| `--format` | `-f` | `html` | Output format. Accepts `html`, `json`, or `text` |
| `--no-open` | | `false` | Write the HTML report without opening a browser |
| `--output` | `-o` | `polyscan-report.html` | Path for the HTML report file |
| `--low-threshold` | | `9` | The highest complexity of the low risk band. When given, it replaces `complexity.low_threshold` in the configuration file |
| `--medium-threshold` | | `19` | The highest complexity of the medium risk band. When given, it replaces `complexity.medium_threshold` in the configuration file |
| `--clone-threshold` | | | The lowest similarity of a reported clone, above 0 and at most 1. Without the flag, each language reports from its lowest [clone type threshold](#clone) |
| `--clone-group-mode` | | `connected` | The algorithm that merges clone pairs into groups. Accepts `connected`, `k_core`, `star_medoid`, `complete_linkage`, or `centroid` |
| `--min-complexity` | | `1` | List only functions with at least this complexity. Scores and summaries still cover every function |
| `--min-cbo` | | `0` | List only types with at least this coupling. Scores and summaries still cover every type |
| `--min-severity` | | `info` | List only dead code findings of at least this severity. Accepts `info`, `warning`, or `critical`. Scores and summaries still cover every finding |
| `--config` | `-c` | | The `.polyscan.toml` file to read. Skips discovery. The file must exist |
| `--exclude` | | | Files and directories to leave out, comma-separated or repeated. A glob without a slash matches a file name or a directory name anywhere on the path. A glob with a slash matches a path relative to the analyzed directory, with `**` for any number of segments. The patterns are added to those of the configuration file |
| `--include-tests` | | `false` | Analyze test files and test code, which are left out by default, for complexity and dead code. They still stay out of clone detection, cohesion, coupling and dependency analysis. When given, it replaces `analysis.include_tests` in the configuration file |
| `--include-generated` | | `false` | Analyze files with a generated-code header, which are left out by default. When given, it replaces `analysis.include_generated` in the configuration file |
| `--verbose` | | `false` | Write a log to stderr: the configuration that was loaded, each file collected or left out with the reason, and the time each analysis took. See [seeing what a run did](index.md#seeing-what-a-run-did) |

Without `--config`, polyscan reads the nearest `.polyscan.toml` in the first path or a directory above it. The file sets the complexity thresholds, the files to leave out and whether test code is analyzed for every language, and a flag takes precedence over it. See [how polyscan finds your config file](../configuration/index.md#how-polyscan-finds-your-config-file). A configuration error ends the command with exit code 1.

The threshold flags are of two kinds. `--low-threshold`, `--medium-threshold`, `--clone-threshold` and `--clone-group-mode` change what the analysis finds, so they can change the health score. `--min-complexity`, `--min-cbo` and `--min-severity` only shorten the lists of the report. Each threshold flag applies to every language that runs its analysis.

## Language coverage

The language of each file is detected from its extension. Complexity and clone detection cover every supported language. Dependency analysis covers Go, Rust, Java and JavaScript/TypeScript. Coupling (CBO) covers Go, Rust, Java and JavaScript/TypeScript, and cohesion (LCOM4) covers Go, Rust and Java. Dead code exists for JavaScript/TypeScript only, and the health score is computed over the dimensions that ran: a dimension a language does not have is left out, not scored as clean.

For Go, Rust, C++ and Java, version control, dependency and build output directories are not walked: any directory whose name starts with a dot, and `node_modules`, `vendor`, `target`, `build`, `dist` and `third_party`. A path named on the command line is analyzed whatever it is called. JavaScript/TypeScript additionally skips a longer built-in list and the files its root `.gitignore` ignores. Further exclusions for every language come from `analysis.exclude` in the configuration file and from `--exclude`; see the [built-in skips](../configuration/reference.md#built-in-skips).

A file that declares itself generated is left out of every analysis. See [generated files](../configuration/reference.md#analysisinclude_generated) for the markers that count. The score summary gives the number of files left out, and the reports list them.

A file that cannot be read is skipped and listed under errors. A file with a syntax error is analyzed without the functions that contain it, counted as partial, and listed under warnings. C++ libraries hit this routinely, because a macro that opens a namespace or declares an attribute is a syntax error without the preprocessor.

## Output behavior

The format determines where results go and what else is printed.

=== "HTML (default)"

    polyscan writes the report to `polyscan-report.html` in the current directory, prints the absolute path, and opens the file in your default browser. The browser step is skipped when `--no-open` is set and also when polyscan detects that it is running inside an SSH session. A short score summary follows on standard output.

=== "JSON"

    The full result document goes to standard output. The score summary goes to standard error, so that redirecting standard output to a file keeps the JSON valid. The [JSON schema page](../output/json-schema.md) documents every field.

=== "Text"

    The full human-readable report goes to standard output, ending with the health score breakdown. No separate summary is printed to standard error, because the text report already contains one.

In every format, polyscan ends with a snippet on standard error that shows the grade of the project as a badge. Paste the Markdown into your README to show it there:

```text
--------------------------------------------------
[Badge] Add this to your README to show off your score:
[![polyscan quality](https://img.shields.io/badge/polyscan-B-yellow)](https://github.com/ludo-technologies/polyscan)

[Star] Finding polyscan useful? https://github.com/ludo-technologies/polyscan
--------------------------------------------------
```

The badge is a fixed image of that run, so update it when the grade changes. polyscan prints no snippet when the grade is `N/A`.

While the analysis runs, polyscan shows one status line on standard error when standard error is a terminal. The line names the current stage, counts the files or analyses that are done, and gives the elapsed time:

```text
Analyzing files 1250/4567 (12s)
```

polyscan erases the line before it prints anything else, so the line is never part of the output. When standard error is a pipe or a file, as in CI, polyscan prints no status line.

## The six analyses

### Complexity {#complexity}

Measures the cyclomatic complexity of every function, which counts the number of linearly independent paths through it: one plus the number of decision points.

For JavaScript and TypeScript, polyscan builds a control flow graph for each function and derives the count from the graph. Starting from a baseline of 1, each of the following adds 1: an `if` or `else if`, a loop, a `catch`, a `case` label, a ternary, and each `&&`, `||`, or `??` operator. A `default` clause adds nothing, the same as `else`, and neither does optional chaining with `?.`. Counting each `case` label means a `switch` scores the same as the equivalent chain of `if` statements.

The other languages count decision points the same way on their own constructs:

| Language | Counted as decision points |
| --- | --- |
| Go | `if`/`else if`; every `for`; each `case` of a `switch`, type switch or `select` (`default` excluded); `&&` and `\|\|` |
| Rust | `if`/`else if`/`if let`; `for`, `while`, `while let`, `loop`; each `match` arm except the last, plus each arm guard; `let ... else`; `&&` and `\|\|`; `?` |
| C++ | `if`/`else if`; `?:`; `for`, range `for`, `while`, `do`; each `case` (`default` excluded); `catch`; `&&` and `\|\|` |
| Java | `if`/`else if`; `?:`; `for`, enhanced `for`, `while`, `do`; each `case` arm of a `switch` statement or expression, in both the `:` and `->` forms (`default` excluded, `case A, B` counted once); each `when` guard; `catch`; `&&` and `\|\|` |

In Go, Rust, C++ and Java, function literals, closures and lambdas are not reported on their own: their decision points count toward the enclosing function, so the Go numbers match gocyclo and the Java numbers match lizard, except for the `when` guard, which lizard does not count. The methods of a Java anonymous class are reported on their own.

Functions are assigned a risk level from two thresholds, which are the same for every language and are set by `complexity.low_threshold` and `complexity.medium_threshold` in the configuration file, or by the `--low-threshold` and `--medium-threshold` flags:

| Risk | Condition | Default range |
| --- | --- | --- |
| Low | complexity ≤ `low_threshold` | 1 to 9 |
| Medium | `low_threshold` < complexity ≤ `medium_threshold` | 10 to 19 |
| High | complexity > `medium_threshold` | 20 and above |

Functions below `--min-complexity` are dropped from the listing; the summary and every score still cover the complete analyzed population.

### Dead code {#dead-code}

*JavaScript/TypeScript only.* Finds code that cannot run and code that nothing uses. polyscan detects two distinct kinds of problem.

Unreachable statements come from the control flow graph. Any basic block that cannot be reached from the function entry is dead. This covers statements after `return`, `break`, `continue`, and `throw`, and branches whose condition can never hold.

Unused declarations come from a cross-file pass that resolves imports and exports across every analyzed file. An exported function that no analyzed file imports is reported, as are unused imports and files that nothing references.

Every finding carries a reason code and a severity. The full set is:

| Reason code | Severity | What it means |
| --- | --- | --- |
| `unreachable_after_return` | Critical | A statement follows a `return` in the same block |
| `unreachable_after_throw` | Critical | A statement follows a `throw` |
| `unreachable_after_break` | Critical | A statement follows a `break` |
| `unreachable_after_continue` | Critical | A statement follows a `continue` |
| `unreachable_after_infinite_loop` | Critical | A statement follows a loop that never exits |
| `unreachable_branch` | Critical | A branch whose condition can never hold |
| `unused_import` | Warning | An imported name is never used in the importing file |
| `unused_exported_function` | Warning | An exported function or class is imported by no analyzed file |
| `orphan_file` | Warning | A file that no analyzed file imports |
| `unused_export` | Info | An exported value other than a function declaration or class is imported by no analyzed file. This includes a variable that holds an arrow function, such as `export const handler = () => {}` |

The six critical reasons come from the control flow graph. The four remaining ones come from the cross-file import and export pass.

Findings below `--min-severity` are dropped from the listing, along with the functions and files that have no other finding. The summary and every score still count them.

!!! note "Cross-file findings depend on the paths you pass"

    The unused-export check can only see the files included in the run. Analyzing `src/components/` alone reports every export in it as unused, because the importers in the rest of `src/` were never read. Pass the whole source root when you care about this finding.

    For the same reason, the `unused_exported_function`, `unused_export` and `orphan_file` checks do not run while a JavaScript/TypeScript file of the run cannot be parsed. The imports of that file are unknown, so any export could be one it uses. The score summary says when this happens.

### Duplicate code {#clone}

Finds fragments that repeat, in every supported language. polyscan compares abstract syntax trees rather than raw text, using the APTED tree edit distance algorithm, so it still matches code whose variables have been renamed or whose statements have moved. To keep the comparison affordable on large codebases, polyscan first narrows the candidate set with MinHash fingerprints and locality-sensitive hashing, then runs the expensive tree comparison only on surviving pairs. Fragments of different languages are never compared with each other.

Clones are graded by how much the copies differ:

| Type | Description | Default threshold | Enabled by default (JS/TS) |
| --- | --- | --- | --- |
| Type 1 | Identical apart from whitespace and comments | 0.85 | Yes |
| Type 2 | Identical after renaming identifiers and literals | 0.80 for Go, Rust, C++ and Java; 0.75 for JS/TS | Yes |
| Type 3 | Copies with statements added, removed, or changed | 0.80 for Go, Rust, C++ and Java; 0.70 for JS/TS | No (JS/TS); reported for Go, Rust, C++ and Java |
| Type 4 | Different code that computes the same thing | 0.65 | Yes (JS/TS only) |

A fragment must be at least 10 lines and 20 syntax tree nodes to be considered, which keeps short boilerplate such as getters out of the results.

`--clone-threshold` sets the lowest similarity of a reported pair for every language. A pair is reported only when it also reaches the threshold of a clone type, so a value below the lowest type threshold of a language changes nothing for that language: 0.80 for Go, Rust, C++ and Java, and 0.65 for JavaScript/TypeScript. Raising the value removes pairs from the analysis itself, so the duplication figures and the Duplication score change with it.

Pairs are merged into groups. `--clone-group-mode` chooses how:

| Mode | A group is |
| --- | --- |
| `connected` | Every fragment that a chain of pairs links together. This is the default |
| `k_core` | Fragments that each pair with at least two others of the group |
| `star_medoid` | The fragments similar to one central fragment |
| `complete_linkage` | Fragments that are all similar to each other |
| `centroid` | Fragments added one at a time, each similar to every fragment already in the group |

In Go, Rust, C++ and Java, test code is analyzed for complexity but excluded from clone detection, because test functions share a skeleton by convention: for Go that is `*_test.go` files; for C++ it is `*_test.*`, `*_tests.*`, `test_*.*` and `*Test.*` source files and any `test` or `tests` directory; for Java it is `*Test.java`, `*Tests.java`, `*TestCase.java` and `*IT.java` files and any `test`, `tests`, `javatests` or `androidTest` directory; for Rust it is `#[test]` functions, items under `#[cfg(test)]`, `tests.rs` and `*_tests.rs` files and any `tests` directory.

### Coupling between objects {#cbo}

*Go, Rust, Java and JavaScript/TypeScript.* Counts how many other types each unit depends on.

For Go, Rust and Java the unit is a type: a Go struct, interface or other named type, a Rust struct, enum, union or trait, a Java class, enum, record, interface or annotation type. Its dependencies are the types named by its declaration (fields, embedded types, method signatures of an interface) and by the bodies of its methods, and only types declared somewhere in the analyzed tree count. A Go name `pkg.T` resolves through the nearest `go.mod` to a package of the tree; a tree without one resolves same-package names only and says so in a warning. A Rust name resolves to a declaration in the same file, or else anywhere in the tree. The standard library, third-party crates and other modules therefore never count. An embedded field or interface and an implemented trait count as inheritance. A type coupled to nothing is not listed, and test files and `#[cfg(test)]` code stay out.

A Java type also depends on the object of a static call or field access, such as `Util.run()` or `Color.RED`, and on the type of a method reference. The class it extends and the interfaces it implements count as inheritance, and annotations do not count. A simple name is looked up in the order javac follows: a member type of the class or of a class that encloses it, a single import, a type of the same package, and an import on demand. A qualified name such as `Outer.Inner` counts as the member type only, not as `Outer`. The JDK and libraries never count. When the tree declares one type twice, as two copies of a source tree do, a reference resolves to the copy under the source root of its own file, and a reference from any other root is left unresolved with one warning per root.

For JavaScript/TypeScript the dependencies come in four kinds: imports, `new` expressions, TypeScript type annotations, and method calls on other objects.

!!! info "For JavaScript/TypeScript this metric is per file, not per class"

    polyscan produces one coupling entry per JavaScript/TypeScript source file, named after the module. The terminal output and the JSON field names still say "classes", which they inherit from the shared metric definition. For those languages, read every count as a per-module count.

| Risk | Condition |
| --- | --- |
| Low | CBO ≤ 3 |
| Medium | 3 < CBO ≤ 7 |
| High | CBO > 7 |

Types below `--min-cbo` are dropped from the listing. The summary and every score still cover every analyzed type.

### Cohesion {#lcom}

*Go, Rust and Java.* Counts the groups that the methods of a type fall into (LCOM4). Two methods are in one group when they use the same field or one calls the other, so a value of 1 means the methods work on shared state and a higher value means the type holds several unrelated sets of methods.

A Go type is measured over the methods of its package, a Rust type over its `impl` blocks, and a Java class, enum or record over its own methods. A Java method uses a field when it reads or writes it through `this` or by its bare name, and the class itself must declare the field, so an inherited field and a field of an enclosing class do not count.

Some methods stay out of the graph and are counted as `excluded_methods`:

- Go and Rust methods without a receiver parameter, Java static methods and Java constructors.
- Stub methods that touch no field, call no sibling method and are called by none.
- Getters and setters of one field that no other method uses.

A type with no method left in the graph is not listed, and test code stays out.

| Risk | Condition |
| --- | --- |
| Low | LCOM4 ≤ 2 |
| Medium | 2 < LCOM4 ≤ 5 |
| High | LCOM4 > 5 |

### Dependencies {#deps}

*Go, Rust, Java and JavaScript/TypeScript.* Builds the import graph and derives from it the circular imports, the maximum dependency depth, and the Martin coupling metrics for each module.

For JavaScript/TypeScript a module is a file. The graph resolves both ECMAScript modules and CommonJS `require` calls. Circular imports are found with Tarjan's strongly connected components algorithm. Dynamic imports are excluded from the cycle check, because a dynamic import does not create a load-time cycle.

For Go a module is a package. Each file's import paths resolve through the nearest `go.mod`: the package's import path is the module path plus its directory, so no path aliasing is involved. `_test.go` files are left out, because their imports describe the tests rather than the package, and so are the `vendor` and `testdata` directories the go tool ignores. An import of the standard library or of another module names no package in the tree and becomes no edge. The compiler forbids import cycles, so the cycle report is always empty for Go, and the value lies in the instability, the distance from the main sequence and the dependency depth. Abstractness is the share of a package's exported type declarations that are interfaces. A Go file outside any `go.mod` cannot be placed in a package; it is reported as a warning and, when no package resolves at all, the dependency dimension is left out of the score.

For Java a module is a package, named by the package declarations of its files, and the files of one package in several directories make one module. Its ID is `java:` followed by the package name, such as `java:com.example.app`. A single-type, on-demand or static import adds an edge when its name leads to a top-level type that a package of the tree declares, or when an on-demand import names that package. An import from the JDK or a library adds no edge, even when its package shares a prefix with a package of the tree. Java accepts import cycles, so the cycle report covers them. Abstractness is the share of a package's public top-level types that are interfaces, annotation types or abstract classes. A file without a package declaration is left out with a warning.

For Rust a module is the root of a crate or one of its top-level modules. A file under the `src` directory of the nearest `Cargo.toml` belongs to the top-level module that its path starts with, so `src/config.rs`, `src/config/mod.rs` and `src/config/filter.rs` are all the module `config`. `src/lib.rs` and `src/main.rs` are the crate root, and so is a file under `src` that the `Cargo.toml` names as the `path` of the library or of a binary. The other binaries under `src/bin` make one module named `bin`. The ID of a node is `rust:` followed by the crate name and the module, such as `rust:proxy` for the root and `rust:proxy::config` for a module.

A `use` declaration or a qualified path adds an edge when it names another module or crate of the tree. A path counts when it starts with `crate`, `self` or `super`, with the name of the file's own crate, or with the name of a dependency that its `Cargo.toml` declares, which covers a dependency renamed with `package = "..."` and a library named with `[lib] name`. In the crate root, a path that starts with the name of a module counts too. A path that names an item of another crate's root, such as `engine::Config`, leads to the root node of that crate. Paths in the arguments of a macro are read as well. A path into the standard library or a crate outside the tree adds no edge.

A module reaches its own crate root the way a child reaches its parent, for example through `use crate::Error`, so that edge is not drawn, and the paths inside one top-level module add none either. An item that the crate root re-exports is not followed to the module that defines it. Rust accepts cycles between the modules of one crate, so the cycle report covers them. Abstractness is the share of a module's structs, enums, unions and traits declared with `pub`, in any form, that are traits.

Test code stays out of the graph: `#[test]` functions, the functions, impls, traits, modules and `use` declarations under `#[cfg(test)]`, the files of a module declared as `#[cfg(test)] mod name;`, and the test files. A file outside `src`, such as an example, a benchmark or a build script, is left out. A Rust file with no `Cargo.toml` that has a `[package]` above it is left out with a warning, and so are the crates of a tree that share one name.

The full graph — nodes, edges, per-module metrics, cycles — is in the `deps` section of the [JSON output](../output/json-schema.md#deps).

## Performance notes

The analyses run concurrently, so the wall clock time is set by the slowest one rather than by the sum. Clone detection is normally the slowest, followed by dead code detection.

Dropping the analyses you do not need is the most effective way to speed up a run:

```bash
# Roughly half the work of a full run on most projects
polyscan analyze --select complexity,deadcode src/
```

The progress bar shown during an interactive run is driven by an elapsed-time estimate rather than by real progress, so it may sit near the end for a while on an unusually large repository. It is not stuck.

## See also

- [Output formats](../output/index.md) for the shape of each report
- [Configuration reference](../configuration/reference.md) for the keys that change the thresholds and the files analyzed
- [CI/CD integration](../integrations/ci-cd.md) for gating a pipeline on the results
