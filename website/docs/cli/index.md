# CLI Reference

polyscan exposes three commands. `analyze` and `check` accept one or more paths, and every path may be a file or a directory.

| Command | Purpose | Fails the build? |
| --- | --- | --- |
| [`analyze`](analyze.md) | Run the full analysis and produce a report | No |
| [`check`](check.md) | Check the code against thresholds for CI | Yes |
| [`version`](version.md) | Print version information | No |

```console
$ polyscan --help
polyscan is a static analyzer that measures code quality across Go, Rust, C++, Java and JavaScript/TypeScript.
It analyzes cyclomatic complexity, code clones, dependencies, dead code, coupling (CBO), and cohesion (LCOM4), with availability depending on the language.

Usage:
  polyscan [command]

Available Commands:
  analyze     Analyze source files
  check       Check code quality against thresholds for CI
  completion  Generate the autocompletion script for the specified shell
  help        Help about any command
  version     Print version information

Flags:
  -h, --help      help for polyscan
      --verbose   Report on stderr the configuration that was loaded, the files collected
                  and left out, and the time each analysis took
  -v, --version   version for polyscan

Use "polyscan [command] --help" for more information about a command.
```

To fail a pipeline on the results, use [`check`](check.md). The [CI/CD page](../integrations/ci-cd.md) shows complete jobs. If you are looking for jscan's `deps` or `init` commands, see [migrating from jscan](../getting-started/migrating-from-jscan.md).

## Seeing what a run did

`--verbose` works on `analyze` and `check`. It writes a log to stderr, so the report on stdout stays as it is:

```console
$ polyscan analyze --verbose --format json . > report.json
Configuration: .polyscan.toml
  analysis.exclude: fixtures
  analysis.include_tests: false
  analysis.include_generated: false
  complexity.low_threshold: 9
  complexity.medium_threshold: 19
left out fixtures: matches an exclude pattern
collected server.go
left out server_test.go: test file
left out status.pb.go: generated file
left out vendor: directory skipped by default
Finding source files: 2ms
Building the dependency graph: 14ms
Analyzing files: 31ms
Detecting clones: 6ms
Measuring cohesion and coupling: 1ms
```

The settings are the ones in effect after the flags are laid over the configuration file, under the names they have in the file. `check` lists its `[check]` thresholds as well. Each file is listed as collected or as left out with the reason: an exclude pattern, a test file, a generated file, or a directory skipped by default. Then comes the time each stage took. JavaScript/TypeScript analyses run side by side, so each is timed on its own line. A JavaScript/TypeScript file that `.gitignore` leaves out is listed as `ignored by .gitignore`.

A directory is listed once and the files under it are not, so a JavaScript/TypeScript file under a directory that `.gitignore` leaves out as a whole does not appear in the log.

The flag has no short form: `polyscan -v` prints the version. [`polyscan version --verbose`](version.md) prints the build information instead.

## Which files polyscan reads

`analyze` walks the directory tree and collects files by extension, dispatching each to its language:

| Language | Extensions |
| --- | --- |
| JavaScript | `.js`, `.jsx`, `.mjs`, `.cjs` |
| TypeScript | `.ts`, `.tsx`, `.mts`, `.cts` |
| Go | `.go` |
| Rust | `.rs` |
| C++ | `.cpp`, `.cc`, `.cxx`, `.hpp`, `.hh`, `.hxx`, `.h`, `.ipp`, `.inl` |
| Java | `.java` |

Header files, `.h` included, are analyzed as C++.

Every language skips its built-in directories and honors the `exclude` patterns of the project's [configuration file](../configuration/index.md) and the `--exclude` flag. The JavaScript/TypeScript collection additionally honors the `.gitignore` at the root of the analyzed path.
