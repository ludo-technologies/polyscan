# polyscan init

Writes a configuration file that lists every setting with its default.

```bash
polyscan init
```

```console
$ polyscan init
Wrote .polyscan.toml
polyscan reads it for any path analyzed in this directory or below it.
```

The file is a `.polyscan.toml` in the current directory. Every setting is in it at its default, under a comment that says what the setting does, so the file changes nothing until you edit it:

```toml title=".polyscan.toml"
[complexity]
# The highest cyclomatic complexity of the low risk band. Must be at
# least 1.
low_threshold = 9

# The highest cyclomatic complexity of the medium risk band. A function
# above it is high risk. Must be greater than low_threshold.
medium_threshold = 19
```

The `[analysis]` and `[check]` sections are written the same way. Remove the settings you do not change if you prefer a short file: a setting the file leaves out keeps its default. The [configuration reference](../configuration/reference.md) documents every key.

Run `init` in the directory you analyze or in one above it, such as the root of the repository. polyscan [finds the file](../configuration/index.md#how-polyscan-finds-your-config-file) by walking up from the analyzed path.

## Flags

| Flag | Short | Default | Description |
| --- | --- | --- | --- |
| `--config` | `-c` | `.polyscan.toml` | The file to write. A directory in the path that does not exist is created |
| `--force` | `-f` | `false` | Overwrite the file if it exists |

## An existing file

`init` does not touch a file that is already there. It fails and names the file:

```console
$ polyscan init
Error: .polyscan.toml already exists: pass --force to overwrite it
```

`--force` replaces the file with the defaults, so the settings in it are lost.

## A jscan configuration file

polyscan does not read the configuration files of jscan, such as `jscan.config.json`, and a run that finds one fails. Once `init` has written a `.polyscan.toml` next to it, that error is gone and the old settings do not apply. `init` warns when the directory has such a file:

```console
$ polyscan init
Wrote .polyscan.toml
polyscan reads it for any path analyzed in this directory or below it.
warning: jscan.config.json is no longer read: move its settings to .polyscan.toml (see https://docs.codescan.dev/polyscan/configuration/)
```

[Migrating from jscan](../getting-started/migrating-from-jscan.md) says which setting goes where.

## A file with another name

polyscan discovers only a file named `.polyscan.toml`. A file with another name has to be passed with `--config` on each run:

```console
$ polyscan init --config ci.polyscan.toml
Wrote ci.polyscan.toml
Pass it with --config: polyscan analyze --config ci.polyscan.toml .
```
