# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `polyscan analyze` ends with a Markdown snippet of a shields.io badge that shows the grade of the project, and a link to star the repository. Both go to standard error in every output format, so a JSON or text report on standard output stays as it was (#193)
- A global `--verbose` flag for `polyscan analyze` and `polyscan check`. It writes a log to stderr: the configuration file that was read and the settings in effect once the flags are laid over it, each file that was collected, each file or directory that was left out with the reason (an exclude pattern, a test file, a generated file, `.gitignore` for JavaScript/TypeScript, or a directory skipped by default), and the time each stage and each JavaScript/TypeScript analysis took. The reports on stdout are unchanged, so `--format json` output can still be piped. The flag has no `-v` shorthand, because `polyscan -v` prints the version, and `polyscan version --verbose` keeps its own meaning (#190)

### Fixed

- A pair of large functions that are near copies of each other is now reported whenever its similarity reaches the clone threshold, in every language. Before, a pair was also dropped when its tree edit distance was above 50, a limit that was not documented and that no setting changed. The limit was a fixed number of syntax nodes, so it hid the copies of the largest functions: two Go functions of more than 200 lines that differed by 50 inserted statements were not reported at similarity 0.85. Projects with large duplicated functions report more clone pairs and can get a lower Duplication score (#264)
- The help text of `polyscan analyze` and of the `--include-tests` flag now says which analyses the flag brings test code back for: complexity and dead code. Test code stays out of clone detection, cohesion, coupling and dependency analysis, as the README already said. Before, the help text read as if the flag applied to every analysis (#265)

## [0.9.0] - 2026-12-15

### Added

- Threshold flags for `polyscan analyze`, each applied to every language that runs its analysis. `--low-threshold` and `--medium-threshold` set the complexity risk bands and replace `complexity.low_threshold` and `complexity.medium_threshold` of the configuration file. `--clone-threshold` sets the lowest similarity of a reported clone, and `--clone-group-mode` chooses the algorithm that merges clone pairs into groups: `connected`, `k_core`, `star_medoid`, `complete_linkage` or `centroid`. These four flags change what the analysis finds, so they can change the health score. `--min-cbo` lists only the types with at least the given coupling, and `--min-severity` lists only the dead code findings of at least the given severity. Like `--min-complexity`, these two only shorten the lists of the report, and the summaries and every score still cover everything analyzed. Before, `--min-complexity` was the only threshold flag (#189)

### Fixed

- A `Cargo.toml` or a `.polyscan.toml` that starts with a UTF-8 byte order mark is read. Some Windows editors write the mark, and Cargo accepts a manifest that has one. Before, the run failed with `toml: invalid character at start of key: ï`

- An import inside a `<script>` element of an Astro template counts as a use of the export it names. Astro bundles a `<script>` element that has no attribute as a module, so polyscan now reads the imports of such an element together with those of the component script. An element with an attribute, such as `is:inline` or `type="application/ld+json"`, is not a module and is not read. Before, an export that only such an element imported was reported as unused. A `<script>` element without its closing tag cannot be read, so the unused export and orphan file checks do not run, as with a component script without its closing `---` line (#257)

- A TypeScript file that holds an angle-bracket type assertion, such as `<number>raw`, is parsed. Files with the `.ts`, `.mts` and `.cts` extensions and Astro component scripts are now read as TypeScript without JSX, and only `.tsx` files are read as TypeScript with JSX, which is the rule TypeScript itself follows. Before, every TypeScript file was read as TSX, so the assertion was a syntax error, the file was skipped, and the skipped file turned off the unused export and orphan file checks for the whole run (#258)

- The Rust coupling analysis no longer counts a name that a file neither declares nor imports as a type of the tree. Such a name can only come from the prelude, a macro or a glob import, so it is looked up across the tree only when the file has a glob import, outside test code, of a module or crate of the tree. The name of an associated type where it is declared or bound, as in `type Item = u8;` and `Iterator<Item = u8>`, and the name of a type alias in its declaration are no longer read as references. Before, a crate that declared a `struct Send` had that type counted as a dependency of every type with a `Send` bound, and a `struct Item` was counted for every `Iterator<Item = ...>`. The coupling counts of Rust types can go down, so Rust projects can get different Coupling scores (#215)

## [0.8.0] - 2026-12-02

### Added

- Dependency analysis for Rust. The nodes are the root of each crate and its top-level modules: a file under the `src` directory of the nearest `Cargo.toml` belongs to the module that its path starts with, and `src/lib.rs` and `src/main.rs` are the crate root. A node's ID is `rust:` followed by its path, such as `rust:proxy` or `rust:proxy::config`. A `use` declaration or a qualified path adds an edge when it names another module or crate of the tree through `crate`, `self`, `super`, the name of its own crate or the name of a dependency that its `Cargo.toml` declares. Paths in macro arguments count, and test code stays out. A module reaches its own crate root the way a child reaches its parent, so that edge is not drawn. Abstractness is the share of the structs, enums, unions and traits declared with `pub` that are traits. Rust accepts cycles between the modules of one crate, so the cycle report and `polyscan check` cover them. Before, a Rust project had no dependency section and no Dependencies score. Rust projects now get that dimension in their health score, so their scores change, and `polyscan check` fails on a Rust module cycle (#221)

- A status line on standard error while `analyze` or `check` runs on a terminal. The line names the current stage, counts the files or analyses that are done, and gives the elapsed time. polyscan erases it before it prints anything else, and prints no status line when standard error is a pipe or a file or when `check` runs with `--quiet`. Before, polyscan printed nothing until the analysis finished, so a large repository looked stalled (#191)

### Changed

- A file that declares itself generated is left out of every analysis, in every language. A file counts when the comments before its first line of code hold the line `// Code generated ... DO NOT EDIT.`, which is the Go convention, or the tag `@generated`, which prost-build, tonic, Relay and many other generators write. The score summary gives the number of files left out, the text and HTML reports list them, and the JSON report lists them in `generated_files` and counts them in `generated_files` of the summary. The new `--include-generated` flag of `analyze` and `check` and the new `analysis.include_generated` setting analyze them as before. The JavaScript/TypeScript dead code analysis still reads the imports of these files, so an export that only a generated file imports is not reported as unused. Before, generated code entered every population, so its functions, clones and types moved the health score of the hand-written code. Projects with generated files get different scores (#220)

### Fixed

- The JavaScript/TypeScript `unused_exported_function`, `unused_export` and `orphan_file` checks do not run while a file of the run cannot be read or parsed, because the imports of that file are unknown. The score summary, the text report and the HTML report say so, and the JSON report sets `cross_file_checks_skipped` in the dead code summary and `dead_code_cross_file_checks_skipped` in the run summary. Before, the exports such a file imported or re-exported were reported as unused, and a barrel that failed to parse made most of the public API look unused (#219)
- The default export of a JavaScript/TypeScript config or setup file, such as `next.config.ts`, `eslint.config.mjs` or `vitest.setup.ts`, is no longer reported as an unused export. A tool loads such a file by name, so nothing imports it. A file counts when `config` or `setup` is one of the dot-separated parts of its name, which is the rule the orphan file check already used. The other exports of the file are still checked (#243)
- The exports that Next.js reads from its metadata, error, middleware and instrumentation files are no longer reported as unused. Under a directory named `app`, these are the default export of `robots`, `sitemap`, `manifest`, `icon`, `apple-icon`, `opengraph-image`, `twitter-image`, `global-error`, `global-not-found`, `forbidden` and `unauthorized` files, `generateSitemaps` in `sitemap` files, and `alt`, `size`, `contentType` and `generateImageMetadata` in the four image files. In the directory that holds the `app` or `pages` directory, these are the default export, the export named after the file and `config` in `middleware` and `proxy` files, `register` and `onRequestError` in `instrumentation` files, and `onRouterTransitionStart` in `instrumentation-client` files (#218)
- The exports that Next.js reads from the files of a Pages Router are no longer reported as unused. Under a directory named `pages`, these are the default export of every file, `getStaticProps`, `getStaticPaths`, `getServerSideProps` and `config`, and `reportWebVitals` in `_app` (#242)
- An exported JavaScript/TypeScript variable that no analyzed file imports is reported as `unused_export`. This covers `export const`, `export let` and `export var`, every name of a declaration with several variables, and the names bound by a destructuring pattern. An exported arrow function, such as `export const handler = () => {}`, is reported the same way, at the info level. Before, these exports had no name in the analysis, so none of them was ever reported. Most projects get new info-level findings, and their dead code scores can drop (#241)
- An import in the component script of an Astro component counts as a use of the export it names, and the exports that Astro reads by convention are no longer reported as unused. The component script is the TypeScript between the two `---` lines at the top of an `.astro` file. polyscan reads its imports for the `unused_exported_function`, `unused_export` and `orphan_file` checks and reports nothing in the component itself. In a directory named `src` that holds an `.astro` file, the exempt exports are the HTTP method handlers, `prerender`, `getStaticPaths` and `partial` in the files under `pages`, `onRequest` in `middleware`, `collections` in `content.config` and `content/config`, and `server` in `actions/index`. Before, every export that only a component imported was reported as unused. An import inside a `<script>` element of the template is not read (#249)
- In the JSON report, a JavaScript/TypeScript file whose only dead code findings are unused exports has an empty `functions` array. Before, the value was `null`
- The Next.js App Router files are recognized when the `app` directory is the first part of a relative path, as in `polyscan analyze .` from the project root. Before, `app/page.tsx` was matched only in a path that had a directory above `app`
- The JavaScript/TypeScript dependency graph resolves imports that start with `@/` or `~/` to the analyzed files they name. No `tsconfig.json` is read: `@/lib/util` resolves to the file whose path ends with `lib/util.ts`, and when several files match, to the one nearest to the importing file. Before, every such import became an external node without a file, so a project that used the alias throughout lost most of its edges, and its cycles, maximum depth and coupling metrics were wrong. Projects that use these aliases get different dependency scores. When an internal import still cannot be resolved, the dependency section of the JSON, text and HTML reports carries a warning with the number of such imports and one example (#246)
- The text and HTML reports show the warnings of the dependency analysis. Before, only the JSON report carried them
- A JavaScript/TypeScript import through `@/` or `~/` resolves whatever the depth of the path after the prefix. Before, a path of more than five segments, the `index` file of a directory included, matched no file, so the exports of a deeply nested file that was imported only this way were reported as unused
- A Go package node of the dependency graph reports its directory in the form of the path given on the command line, as the Go findings and the Java and JavaScript/TypeScript nodes already do. Before, the `file_path` of such a node and of its module metrics was always absolute, and so was the directory in the warning for a Go file without a `go.mod` above it (#136)

## [0.7.0] - 2026-11-18

### Added

- Java support. `.java` files get cyclomatic complexity, nesting depth and clone detection. Methods with a body, constructors and compact record constructors are functions, named after the classes, enums, records and interfaces that enclose them, such as `Outer.Inner.method`. Lambdas count toward the enclosing method, and the methods of an anonymous class are reported on their own. Test files follow the Maven, Gradle, Bazel and Android conventions: `*Test.java`, `*Tests.java`, `*TestCase.java` and `*IT.java` files and any `test`, `tests`, `javatests` or `androidTest` directory
- Class cohesion (LCOM4) for Java. Each class, enum and record is measured over its methods, which share a field when they read or write it through `this` or by its bare name. Either form counts when the class itself declares a non-static field or a record component of that name, and a bare name only when no parameter, local variable or pattern variable of the method hides it. A call without an object or through `this` links a method to the sibling methods of that name, every overload included. Static methods and constructors are listed as excluded, and a call of an inherited or static method links nothing. The methods of an anonymous class, a field of an enclosing class and a field inherited from a superclass are not part of a class's measure (#228)
- Class coupling (CBO) for Java. Each class, enum, record, interface and annotation type is measured over the types its declaration and its methods name. These include the object of a static call or field access, such as `Util.run()` or `Color.RED`, and the type of a method reference. The class it extends and the interfaces it implements count as inheritance, and annotations do not count. A simple name is looked up in the order javac follows: a member type of the class or of a class that encloses it, a single import, a type of the same package, and an import on demand. A qualified name such as `Outer.Inner` counts as the member type only, not as `Outer`. Only types of the analyzed tree count, so the JDK and libraries stay out. When the tree declares one type twice, as two copies of a source tree do, a reference resolves to the copy under the source root of its own file. A reference from any other root is left unresolved, with one warning per root (#229)
- Dependency analysis for Java. The nodes are the packages of the tree, named by their package declarations, and the files of one package in several directories make one node. A node's ID is `java:` followed by the package name, such as `java:com.example.app`, and its name is the package name. A Go import path cannot contain a colon, so a Java package named like a Go import path, such as `example.com`, stays a separate node. A single-type, on-demand or static import adds an edge when its name leads to a top-level type that a package of the tree declares, or when an on-demand import names that package. An import from the JDK or a library adds no edge, even when its package shares a prefix with a package of the tree. Abstractness is the share of the public top-level types of a package that are interfaces, annotation types or abstract classes. Unlike Go, Java accepts import cycles, so the cycle report and `polyscan check` cover them. Files without a package declaration are left out with a warning (#230)

### Changed

- Go, Rust and Java cohesion (LCOM4) leaves a getter or setter out of the graph when no other method uses its field. Such a method is listed in `excluded_methods`, and its field stays in `instance_variables`. A getter returns one field of the receiver, and a setter assigns one from a value that does not use the receiver. Either may also return the receiver or a constant and guard its argument with an assertion or an `if` that only panics or throws. The method stays in the graph when another method calls it, when it calls a sibling method, or when a method that is not such a getter or setter touches the field. Before, each of these methods stood as a group of its own, so a builder with six independent setters reported `lcom4: 6`. A type whose every method is such a getter or setter is no longer listed (#234)
- A clone group is labeled with the weakest clone type among its pairs. A group in which two members are identical and a third only matches after renames is now Type-2. Before, the identical pair made the whole group Type-1. The group type does not change the health score (#226)

### Fixed

- A call links the calling method to every method of that name in the cohesion (LCOM4) analysis. Before, only one of the methods sharing a name was linked, so a Rust trait method that forwards to the inherent method of the same name stood as a group of its own, and which copy was linked could vary from run to run (#216)
- A Go or Rust method whose only call goes to a method without a receiver parameter, such as a Rust associated function or a Go method with an unnamed receiver, is excluded from cohesion (LCOM4) as a stub. Before, the call kept the method in the graph as a group of its own, although it reaches no instance state
- Rust coupling (CBO) counts a type named inside a macro argument, either as a path segment, such as the `State` of `matches!(s, State::Up)`, or as a struct literal, such as `vec![Update { port: 1 }]`. The path before the name decides whether it belongs to the tree, as it does outside a macro, so `std::io::ErrorKind` inside a macro stays out. A bare name in a macro argument, such as `Some` or an argument of `format!`, is not read as a type. Before, a type referred to only inside a macro was missing from `dependent_classes` (#225)

## [0.6.1] - 2026-11-01

### Fixed

- The statements of a JavaScript/TypeScript `else` branch are built into the control flow graph. Every `else if` adds one decision point to cyclomatic complexity, a `return` in an `else` ends its branch, and the code after an `if`/`else` whose branches all return is reported as unreachable. The `else` subtree also loses one wrapper node, so clone similarity can change slightly. Before, the `else` clause was never entered, so the complexity of an `else if` chain was too low and dead code after an exhausted `if`/`else` was not found (#206)
- A JavaScript/TypeScript `finally` block is reachable when its `try` or `catch` ends with a `return`, `throw`, `break` or `continue`. The code after the `try` statement is still reported as unreachable when every path out of the `try` and `catch` jumps. Complexity is unchanged, because exception edges do not count toward it. Before, such a `finally` block was reported as `unreachable_branch` (#172)
- A dead JavaScript/TypeScript region that starts after a `return`, `throw`, `break` or `continue` is reported as one critical finding with the reason of that terminator. Before, a block further down the region, such as the body of an `if`, a loop or a `catch`, took no reason from the terminator and was reported as a separate `unreachable_branch` warning. A region whose nested `if` or loop ends before more dead code is still split at the closing brace (#211)
- A TypeScript `abstract class` and a JavaScript/TypeScript class expression are built as class nodes, so clone detection compares them as it does a class declaration, and an exported abstract class is a named export that the unused export check sees. The class builder also keeps type parameters, so an import used only in a type parameter constraint or default is no longer reported as unused. Before, both forms fell through to the generic builder and were never offered as class fragments (#158)
- Rust coupling (CBO) leaves out the types of other crates. A reference keeps the path it is written with, a bare name is followed through the `use` declarations of its file, and a path whose first segment is not `crate`, `self`, `super`, a crate of the tree or one of its modules names a type of another crate. The crate names come from the nearest `Cargo.toml`, so a binary or another workspace crate still reaches the library by its crate name, by a leading `::` or through a dependency renamed with `package = "..."`. A name that `use` declarations in different scopes of one file import from different paths is left unresolved with a warning. Before, `std::fs::File`, `walkdir::DirEntry` and similar types counted toward `coupling_count` (#213)
- A Rust item with a comment between its `#[test]` or `#[cfg(test)]` marker and the item is recognized as test code and left out of the analysis by default. Before, the comment broke the match and the item was analyzed as production code (#180)

## [0.6.0] - 2026-10-10

### Added

- `polyscan check` checks the code against thresholds for a CI quality gate. It exits 0 when it finds no issues, 1 when it finds quality issues, and 2 when the analysis fails, including on an invalid flag. By default it fails on a function with cyclomatic complexity above 10, on critical JavaScript/TypeScript dead code, and on any circular dependency. A file that cannot be read or parsed also fails it. `--select`, `--max-complexity`, `--max-cycles`, `--allow-dead-code`, `--allow-circular-deps`, `--allow-parse-errors` and `--quiet` adjust the check (#182)
- One configuration file, `.polyscan.toml`, configures every language. polyscan reads the nearest one in the first analyzed path or a directory above it, or the file given with the new `--config`/`-c` flag of `analyze` and `check`. `[analysis]` sets `exclude` and `include_tests`, `[complexity]` sets the risk thresholds, and `[check]` sets the thresholds of `polyscan check`. A flag takes precedence over the file, and `--exclude` adds to its patterns. An unknown key, an invalid value or a malformed exclude pattern fails the run, and so does a malformed `--exclude` pattern, which was ignored before (#183)

### Changed

- polyscan no longer reads the jscan configuration files, such as `jscan.config.json`, or the `JSCAN_CONFIG` variable. A run that finds one before any `.polyscan.toml` fails with a message that names the file. Move `complexity.low_threshold` and `complexity.medium_threshold` to `.polyscan.toml` as they are, and move the `analysis.exclude_patterns` entries beyond the built-in list to `analysis.exclude`. The other jscan keys have no replacement in the file. They include `analysis.include_patterns`, `analysis.recursive`, `output.min_complexity`, `output.sort_by`, `dead_code.min_severity` and `dead_code.sort_by`. Use `--min-complexity` in place of `output.min_complexity` (#183)
- The complexity risk thresholds apply to Go, Rust and C++ as well as to JavaScript/TypeScript. Before, Go, Rust and C++ always used the defaults of 9 and 19 (#183)
- A JavaScript/TypeScript file that cannot be read or parsed no longer makes `analyze` print a JavaScript clone analysis error. The file is still listed under errors and charged to the health score, as it is for the other analyses

### Fixed

- A command error is printed once. Before, every error was printed twice
- A JavaScript/TypeScript `throw` no longer counts as a decision point in cyclomatic complexity, and it is no longer counted in `exception_handlers`. Each `catch` clause counts as one decision point and one exception handler instead, as in C++. Before, every `throw` added one to the complexity of its function, so complexity scores and risk levels were too high on code that throws (#171)
- A JavaScript/TypeScript function declaration nested in another function is reported once in complexity analysis. Before, a declaration nested in a function declaration was left out, and a declaration nested in an arrow function, a method or an exported function was reported a second time as `name_<line>`, which also inflated `total_functions` (#135)
- Rust cohesion (LCOM4) links `self.x`, `self.m()` and `Self::f()` inside macro arguments, such as those of `format!`, `write!` or `assert!`, to the methods that use them. Before, those accesses were not seen, so methods lost their links and a method whose only field accesses were inside a macro was left out as a stub (#177)

## [0.5.2] - 2026-10-08

### Fixed

- A Rust `match` arm followed by a line or block comment counts as a decision point in cyclomatic complexity. The last arm is still not counted. Before, an arm followed by a comment was left out, so the complexity was too low (#178)

## [0.5.1] - 2026-10-03

### Fixed

- A TypeScript type-only import or export (`import type`, `export type`) is not a load-time edge in circular dependency detection, because the compiler erases it. Dynamic `import()` was already left out for the same reason. An inline `import { type X }` still counts as a load-time edge. Coupling metrics are unchanged. Before, a cycle that closed only through type-only imports was reported as a circular dependency (#175)

## [0.5.0] - 2026-09-27

### Changed

- A JavaScript/TypeScript arrow function or anonymous function expression is named after the binding it is assigned to: a variable declarator, an object property or a class field, including a `#private` field. This matches `Function.prototype.name`. A named function expression keeps its own name, and a function under a computed key stays anonymous. Before, such functions were reported as anonymous in the complexity and dead code findings. Scores, metrics and clone results are unchanged (#170)
- A clone group holds only members that a reported clone pair connects. The detector splits a group again after suppressed members are dropped and after the type filter drops Type-3 pairs. Before, the filter kept or dropped each group whole, so a group could hold a member that only a filtered pair connected. Clone and group counts can change on a JavaScript/TypeScript project (#174)

### Fixed

- A TypeScript type-only import or export counts as used or is left out of the unused export check. Both the statement form (`import type { X }`, `export type { X }`) and the inline form (`import { type X }`) are recognized. Before, they were reported as unused code (#166)
- Code after a JavaScript/TypeScript `switch` is reachable when an earlier case ends in `break` and the `default` case throws or returns. The parser keeps every statement of a case body, and a `break` jumps to the exit of the nearest enclosing `switch` or loop. Before, only the first statement of a case was kept and a `break` only exited loops, so the code after the switch was reported as unreachable (#169)
- A dead JavaScript/TypeScript `try` statement is reported from its header, including a `try` with an empty body. Before, the finding started at the first statement of the catch or finally body (#174)
- Go cohesion (LCOM4) links a method value such as `register(s.handle)` to the method it names, as a call would. Before, it was counted as a field named after the method (#174)
- The JavaScript/TypeScript coupling (CBO) summary is computed over the full class population before display filters apply. `polyscan analyze` sets no such filter, so the CLI output is unchanged (#174)

## [0.4.1] - 2026-09-20

### Fixed

- A JavaScript/TypeScript symbol re-exported from a barrel file counts as used, and a file reached only through a re-export counts as reachable. Both `export * from './mod.js'` and `export { named } from './mod2.js'` are followed as edges of the import graph, an aliased re-export is tracked under the name the source file declares, and `export *` does not carry a default export. Before, a library that publishes its API through an `index.ts` barrel had that whole API reported as unused exports and the files behind the barrel reported as orphans (#155)
- Go, Rust and C++ coupling (CBO) measures the share of coupled types against every type the analysis found, not against the coupled types alone. The report still lists only the types that are coupled and carries the full population in `total_classes`, which the summary counts, places in the `0` bucket of the distribution and averages over. Before, the denominator held the problem types only, so a package of twelve decoupled types scored 100 on coupling while the same package with one coupled type added scored 0, taking the health grade from A to B (#153)
- A JavaScript/TypeScript import used in a class heritage clause, in a decorator or in a return-type annotation counts as used. The parser keeps the identifiers of `extends` and `implements`, the decorators of a class, of a method and of an exported declaration, and the return type of every function-like declaration. Before, those identifiers never reached the internal AST and the dead code analysis reported the imports as unused, even though `extends` and a decorator reference the binding at runtime. Type-parameter declarations are still not traversed, because a type parameter that shadows an imported name would look like a use of it (#154)
- JavaScript/TypeScript coupling (CBO) counts a method receiver only when the name it resolves to is imported. A method called on a function parameter, on a local `const` or `let`, on a destructured binding or on a module-private constant no longer records that name as a coupled class. Before, a call such as `cache.set(label, value)` on a local Map counted `cache` as coupling, so `coupling_count` was inflated on most non-trivial files and the risk level could reach high on ordinary code (#150)
- An imported class used as a constructor counts its module once in JavaScript/TypeScript coupling (CBO). `new Widget()` on an imported `Widget` resolves to the module the name comes from, through a default, named, aliased or namespace import, and a module classified as a builtin stays excluded unless builtins are included. Before, the single import was counted twice, once under the normalized module name and once under the raw constructor identifier (#151)

## [0.4.0] - 2026-09-17

### Added

- The analyze JSON document carries a top-level `schema_version`, currently `1`, that changes only when a documented key is renamed, removed or changes type
- The analyze JSON document carries a top-level `diagnostics` array, one record per file the run could not read or parse, each with a `code` of `read_error` or `parse_error`, the file path and a message. The key is omitted when every file was analyzed. Before, a consumer had to parse the `errors` strings of the individual analyses to tell a read failure from a parse failure (#140)

### Changed

- Each module in `deps.analysis.module_metrics` no longer carries `lines_of_code`, `function_count`, `class_count`, `maintainability`, `technical_debt`, `transitive_dependencies` or `package`. The dependency analysis measured none of them, so each one was serialized as a fixed zero, an empty list or an empty string that a consumer could not tell apart from a real measurement. File sizes are reported in `module_quality`, and `deps.analysis.dependency_matrix` holds the full edge set to walk for a module's transitive dependencies (#144)
- The Go, Rust and C++ risk level is derived from the complexity with flat dispatch collapsed. A `switch` or `match` that holds no decision point beyond its own arms counts as a single decision point, because its arm count measures the width of a lookup table rather than branching logic; an arm that branches, loops, guards or holds a nested switch keeps the whole construct counted arm by arm, the uncounted arms included: the `default` of a Go or C++ switch and the last arm of a Rust match. The reported `complexity` is unchanged and stays comparable with gocyclo. Before, a Bubble Tea or tview key handler whose every arm delegates to a method reached medium or high risk on its arm count alone (#142)
- The Go, Rust and C++ risk level also collapses the short-circuit operators of one returned expression into a single decision point. The operands of `return a && b && c && d` decide the value the function hands back rather than the path it takes to its one exit, so they are not separate paths through it; the operators of a condition, of an assignment, and of a returned expression that holds a branch of another kind, such as a ternary or a closure that branches, stay counted one by one. Each value of a multi-value Go return is an expression of its own, and the statements of a closure or lambda body belong to the function that holds it rather than to the expression the closure sits in. A Rust function returns the tail expression of its body, and a closure its tail or its whole expression body, while the tail of an inner block is not a return. The reported `complexity` is unchanged and stays comparable with gocyclo. Before, a short validation predicate reached the complexity of a function with real branching on its operator count alone (#143)
- JavaScript/TypeScript coupling (CBO) reports the names a file's type annotations reference in `type_hint_dependencies`, and those names stay out of `coupling_count` and the risk level. TypeScript erases a type annotation at compile time, so it declares a dependency without exercising one. Before, the breakdown was always 0 because the annotations were never read

### Fixed

- Go and Rust cohesion (LCOM4) no longer counts a stub method as a group of its own. A method that touches no field, calls no sibling method and is called by none, such as a constant return an interface requires or a placeholder that only panics, is listed in `excluded_methods` instead. Before, a type implementing a four-method interface with one stateful method reported `lcom4: 4` (#139)
- A JavaScript/TypeScript selection that parses but declares no function, such as a directory of type declarations, is a normal empty complexity result. Before, the whole complexity section was dropped with "no functions found to analyze"
- Every collection in the analyze JSON document is present even when empty, as `[]` or `{}`. Before, `dead_code.files`, the coupling summary, `base_classes`, the dependency cycle and coupling lists, `longest_chains`, and each module's `direct_dependencies`, `dependents` and `public_interface` were `null` when there was nothing to list, and `public_interface` was never filled in; it now lists the module's exports. The never-populated `most_depended_upon_classes` key is gone from the coupling summary
- File paths in a report are spelled the way the analyzed path was given on the command line, for every language. Before, when the target resolved outside the working directory, Go, Rust and C++ findings carried an absolute path while JavaScript/TypeScript findings carried the relative one, so a single report held two spellings of the same file (#136)
- Go methods declared on a type-alias receiver (`type Alias = Base`; `func (a *Alias) M()`) are attributed to the aliased type in the coupling (CBO) analysis, and a field or parameter typed by an alias credits that type too. Before, the alias was not a declared type, the methods were dropped, and `Base` reported no coupling (#133)

## [0.3.3] - 2026-09-12

### Added

- `polyscan analyze --exclude` leaves files and directories out of every analysis, for every language. A pattern without a slash is a glob matched against the file name and against each directory on the path (`fixtures`); a pattern with a slash is matched against the path relative to the analyzed directory, with `**` for any number of segments (`src/generated/**`). The patterns follow the rules of `exclude_patterns` in `jscan.config.json`, and for JavaScript/TypeScript they are added to that file's own exclude patterns

### Changed

- Test files and test code are left out of every analysis by default, where before they were analyzed for complexity and, for JavaScript/TypeScript, for everything. Go `*_test.go`; Rust `#[test]` functions, `#[cfg(test)]` items, `tests.rs`, `*_tests.rs` and `tests/`; C++ `*_test.*`, `*_tests.*`, `test_*.*`, `*Test.*`, `test/` and `tests/`; JavaScript/TypeScript `*.test.*`, `*.spec.*` and `__tests__/`. `--include-tests` restores the previous behavior, with test code still out of clone detection, cohesion, coupling and dependency analysis

### Fixed

- A Rust type declared in one file with `impl` blocks in another was counted twice in the report overview, because the cohesion analysis filed it under the file of its first method while the coupling analysis filed it under the declaring file. The cohesion analysis now uses the declaring file too, so the two rows merge into one class (#131)
- A bare Rust type name that resolves to more than one declaration in the tree is left unresolved in the coupling analysis, with a warning. Before, a reference to such a name was assigned to whichever declaration was found first, while an `impl` block for it was dropped (#132)

## [0.3.2] - 2026-09-10

### Changed

- The `cbo` and `deps.analysis` sections of the JSON report now use snake_case keys, as every other section does and as pyscn's `cbo` and `system.dependency_analysis` output does. The domain structs behind them had no `json` tags, so a report contained `Classes` and `Instability` next to `total_files` and `health_score`. A consumer that decoded the PascalCase keys must switch to the snake_case ones (#128)

## [0.3.1] - 2026-09-10

### Fixed

- A relative JavaScript/TypeScript import written with the extension of the compiled output, as `Node16` and `NodeNext` module resolution require, now resolves to the TypeScript source. `import { x } from './foo.js'` reaches `foo.ts`, `foo.tsx` or `foo.d.ts`, `.jsx` reaches `.tsx`, and `.mjs` and `.cjs` reach `.mts` and `.cts`, with the same rewrite applied to index files and path aliases. Before, the specifier became an external module of the dependency graph, the target file was reported as an entry point, and its exports were reported as unused (#126)

## [0.3.0] - 2026-09-09

### Added

- Class coupling (CBO) for Go and Rust. `polyscan analyze` counts, for each type, the other types of the analyzed tree that its declaration and methods refer to, and scores the result in the Coupling dimension with the thresholds pyscn uses (low up to 3, medium up to 7). Only types the tree declares count: for Go an unqualified name is a type of the same package and `pkg.T` resolves through `go.mod` to a package of the tree, for Rust a bare name resolves to a declaration in the same file or elsewhere in the tree, so the standard library and other modules never count. An embedded field or interface and an implemented trait count as inheritance. Types coupled to nothing, test files and `#[cfg(test)]` code stay out. A Go tree without a `go.mod` keeps only its same-package references, with a warning. In the report a Go or Rust type can now have both a coupling and a cohesion row, and the class count in the overview counts it once
- Class cohesion (LCOM4) for Go and Rust. `polyscan analyze` measures, for each type, how many groups its methods fall into when two methods are connected by a shared field or a call between them, and scores the result in a Cohesion dimension with the thresholds pyscn uses (low up to 2, medium up to 5). A Go type is measured over every method of its package, since they may be spread across files; a Rust type over the `impl` blocks in a file. Methods without a receiver parameter, such as Rust associated functions and Go methods with an unnamed receiver, cannot touch instance state and are listed as excluded. Test files and `#[cfg(test)]` code stay out. `--select lcom` runs it alone
- Dependency analysis for Go. `polyscan analyze` builds the package import graph of a Go tree, resolving each import through the nearest `go.mod`, and reports the same instability, abstractness, main-sequence distance, depth and longest chains it reports for JavaScript/TypeScript, scored in the Dependencies dimension. Abstractness is the share of a package's exported type declarations that are interfaces. Test files, `vendor` and `testdata` directories, and imports of other modules stay out of the graph, and a tree without a `go.mod` leaves the dimension out with a warning rather than scoring it clean

### Changed

- A Rust `impl` names its type by the bare identifier, so the methods of `impl G<T>` read `G::m` instead of `G<T>::m`, and `impl G<i32>` and `impl G<String>` are blocks of one type in the cohesion and coupling analyses. An impl for a reference type such as `&Foo` is a block of `Foo`

### Fixed

- Go, Rust and C++ analysis no longer walks into version control, dependency and build output directories. A directory whose name starts with a dot, such as `.git`, and `node_modules`, `vendor`, `target`, `build`, `dist` and `third_party` are skipped; a path named on the command line is still analyzed whatever it is called. Before, a Rust project's `target` directory and a Go project's `vendor` directory were analyzed as if they were the project's own code
- `--output` is honored for JSON and text reports. `polyscan analyze --format json --output report.json` wrote the report to stdout and ignored the path; it now writes the file, and the default for JSON and text stays stdout (#125)
- The Go cohesion analysis sees a field behind a chained index. tree-sitter-go parses `t.m[k][k]` as a type instantiation, so a method that touched a field only through a nested map or slice index was not connected to the methods sharing that field (#117)
- The `package` flag of a JavaScript/TypeScript module survives into its dependency metrics, so package and non-package modules are told apart in the report again (#124)
- A runtime error no longer prints the command usage after the error message (#121)

## [0.2.2] - 2026-09-05

### Changed

- Clone pairs for Go, Rust and C++ are reported from similarity 0.80 instead of 0.70, and the duplication penalty saturates at a 60 percent fragment ratio instead of 30 percent. Pairs between 0.70 and 0.80 were mostly functions that share a shape rather than code, such as two output formatters' `switch` statements, and the 30 percent saturation scored cobra and polyscan at 25/100 and testify and afero at 0/100 on duplication. With the new settings those repositories score 70, 70, 50 and 30, and pyscn moves from 0 to 60 (#105)

## [0.2.1] - 2026-09-05

### Fixed

- Nesting depth is computed for Go, Rust and C++. The generic engine had no notion of nesting, so the directory rows for those languages always printed an average of 0.00 and a maximum of 0. Each language now declares a nesting query and the engine measures a function's depth the way the JavaScript analyzer does: the body is depth 0, an else-if continues its chain, and code in a separately extracted function is that function's own (#94)
- Parse errors are charged to the health score whichever analyses ran. Skipped files were counted only by the complexity analysis, so a run that left complexity out of `--select` scored unparsable files as clean. The dead-code rate is also divided by the files dead code analysis covered, so Go, Rust and C++ files in a mixed tree no longer dilute the JavaScript-only rate (#92)
- The report header shows the real project directory. A relative target such as `polyscan/` printed the project name twice because the common directory was the relative path itself; the analyzed files are resolved to absolute paths first
- The complexity penalty saturated once the weighted ratio of medium and high risk functions reached 5 percent, so a mostly clean codebase with a few complex functions scored 0/100 on complexity. It now saturates at 30 percent, matching the documented intent, and any function above the medium threshold costs at least one point so the score only reads 100 when no function is at risk (#96)

## [0.2.0] - 2026-09-03

### Added

- JavaScript and TypeScript analysis, moved in from jscan. `polyscan analyze` runs complexity, dead code, clone detection, class coupling (CBO) and module dependency analysis on `.js`, `.jsx`, `.ts` and `.tsx` files, reads an existing `jscan.config.json` (or any of the other accepted names) when present, and the `jscan` npm package became a deprecated wrapper around this CLI

### Changed

- One report, one health score across languages. `polyscan analyze` renders every language into the jscan-style report (health score, verdict, per-dimension cards, hotspot files) as HTML, JSON and text; the separate JavaScript report (`polyscan-report.js.html`, the `javascript` JSON key) is gone
- The health score is computed over the dimensions that ran: each enabled dimension is charged against its own maximum, and a dimension a language does not have (dead code, coupling and dependencies outside JavaScript/TypeScript) is left out of the score rather than scored as clean
- `--select` now covers every analysis (`complexity`, `deadcode`, `clone`, `cbo`, `deps`, default all) and applies across languages
- One JSON shape for every language, with `language` on every function and clone fragment

## [0.1.0] - 2026-08-28

The first release of the multi-language analyzer. One `polyscan` binary detects the language of each file by its extension and runs the same analyses on Go, Rust and C++.

### Added

- `polyscan analyze` with an HTML report, opened in the browser by default, and `--format json` and `--format text` for stdout. `--select complexity,clone` chooses the analyses, `--min-complexity` filters the listed functions, `--output` names the HTML file and `--no-open` skips the browser
- Cyclomatic complexity per function, following the `core/cfg` conventions: one point per two-way branch or loop, one per switch or match case with the default excluded, one per short-circuit operator, and one per exception edge (`?` in Rust, `catch` in C++). Closures and lambdas count toward the enclosing function. Go numbers match gocyclo
- Clone detection over functions of at least 10 lines of code and 20 syntax nodes, through `core/clone`: the APTED tree edit distance with a per-language cost model, Type-1 to Type-3 classification, connected grouping with the shared dedupe passes, and MinHash banding above 10,000 candidate pairs. Test code is analyzed for complexity but excluded from clone detection: `*_test.go`; Rust `#[test]` functions, `#[cfg(test)]` items, `tests.rs`, `*_tests.rs` and `tests/`; C++ `*_test.*`, `*_tests.*`, `test_*.*`, `*Test.*`, `test/` and `tests/`
- A generic tree-sitter engine. A language is a grammar plus declarative queries: function definitions, enclosing scopes, decision points, test code, and a clone spec naming identifiers, literals, structural patterns and cost tiers
- Go, Rust and C++ definitions. Headers, `.h` included, are analyzed as C++
- A file with a syntax error is analyzed without the functions that contain the error and reported as partial with a warning; a file that cannot be read is skipped and reported as an error
- Distribution through npm (`npx polyscan`), with native builds per platform, and `go install github.com/ludo-technologies/polyscan/polyscan/cmd/polyscan@latest`

### Known limitations

- C++ is parsed without the preprocessor: every `#if` branch is analyzed, macros are not expanded, and code whose syntax needs expansion is left out of the file's partial result
- Rust macro invocations are opaque token trees, and the bundled grammar predates Rust 2024 syntax such as `unsafe extern` blocks
- Type-4 (semantic) clones are not reported; polyscan runs no control-flow or data-flow analysis
