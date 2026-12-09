# Analyze a TypeScript Project

polyscan reads TypeScript directly. It does not run `tsc`, does not read `tsconfig.json`, and does not need your project to compile. Everything it reports comes from parsing the source with a TypeScript grammar, which is why it works on a project that is mid-refactor and currently full of type errors.

That design has consequences worth understanding before you trust the output.

## What polyscan understands

These TypeScript constructs are parsed and analyzed normally:

| Construct | Handled |
| --- | --- |
| Type annotations and generics | Yes. Generic functions and classes are analyzed like any other |
| `interface` and `type` declarations | Yes, and they count toward coupling |
| `enum` | Yes |
| Class methods, getters, setters | Yes, each measured as its own function |
| `import type` and `export type` | Yes. Included as dependency graph edges |
| `.ts`, `.tsx`, `.mts`, `.cts` | Yes, all four extensions are collected |
| Angle-bracket type assertions (`<number>raw`) | Yes, in `.ts`, `.mts` and `.cts` files and in Astro component scripts. A `.tsx` file reads the bracket as a JSX element, as TypeScript does |
| Decorators | Parsed. The decorated class and its methods are analyzed normally |
| Nullish coalescing (`??`) | Yes, and it adds 1 to cyclomatic complexity |
| Optional chaining (`?.`) | Parsed, but it does **not** add to cyclomatic complexity |

Type-only imports are treated as real edges in the dependency graph because they express a design dependency, even though they vanish at compile time.

## What polyscan does not do

Because there is no type checker involved, polyscan cannot reason about types across files. It will not tell you that a function returns the wrong type or that an interface member is unused. Use `tsc --noEmit` for that. polyscan answers a different question, which is whether the code is structured in a way you can keep working with.

### Path aliases are resolved by file path

polyscan does not read the `paths` of your `tsconfig.json`. It resolves an import that starts with `@/` or `~/` from the paths of the analyzed files instead.

```ts title="src/app/main.ts"
import { label } from "@/lib/util";
import type { Role } from "@/lib/types";
```

The rest of the specifier, `lib/util` here, is matched against the end of each analyzed file path, with the same extension and `index` file rules as a relative import. `src/lib/util.ts` matches, so the dependency graph gets an edge from `src/app/main.ts` to `src/lib/util.ts`:

```console
$ polyscan analyze --format json --select deps src/ 2>/dev/null \
    | jq -r '.deps.graph.nodes | keys[]'
src/app/main.ts
src/lib/types.ts
src/lib/util.ts
```

When several files match, polyscan takes the directory in front of the matched ending as the directory the alias stands for, and picks one match in this order:

1. A directory that contains the importing file wins, and the deepest one first. In a monorepo where each app maps `@/*` to its own folder, an import in `apps/web` resolves to a file of `apps/web`.
2. Otherwise the directory that shares the most leading directories with the importing file wins, and then the shallowest one. This is how `tests/util.test.ts` reaches `src/lib/util.ts`.

When that order does not single out one file, the import is left unresolved.

An unresolved import becomes an external node named after the specifier, such as `@/lib/util`, and adds no edge between two files. The `deps` section then carries a warning that counts these imports and names one of them:

```text
3 of 120 internal imports could not be resolved to an analyzed file, such as "@/lib/generated" in app/page.tsx
```

The count covers relative imports as well as aliased ones. An import of a file that polyscan does not analyze, such as a stylesheet, is not counted. The warning appears in the JSON, text and HTML reports.

The limits are:

- **Only the `@/` and `~/` prefixes are recognized.** Another alias, such as `@app/lib/util` or `#lib/util`, is treated as a package and adds no edge. There is no configuration key for path aliases.
- **The result can differ from your `tsconfig.json`.** polyscan picks by file path, so an alias that maps to an unusual directory can resolve to another file of the same name, or stay unresolved.

Relative imports such as `./util` and `../lib/util` do not depend on any of this.

### Vue single-file components are not parsed

`.vue` files are not collected, so the `<script>` block inside them is never analyzed. The `.ts` and `.js` files in a Vue or Nuxt project are analyzed normally. Support is on the roadmap.

## Recommended setup

### 1. Check the exclude patterns first

An exclude pattern without a slash matches a whole file or directory name, so `dist` skips a directory named `dist` and leaves `src/utils/distance.ts` alone. Any pattern that names a directory you did not mean to exclude removes every file under it, and nothing in the output mentions the missing files. The only clue is a low count on the `Analyzing N files...` line.

jscan versions up to 0.9.0 matched a pattern against any part of a path, so the default entries `out` and `dist` silently dropped `src/routes/`, `src/layout/`, `app/**/layout.tsx`, `src/checkout/`, and `src/utils/distance.ts`. polyscan matches whole names only.

For JavaScript/TypeScript, polyscan already skips `node_modules`, `dist`, `build`, `.next`, `.nuxt`, `.turbo`, `coverage`, minified files and the rest of a built-in list, and it adds your `analysis.exclude` patterns to that list. You only write what is specific to your project:

```toml title=".polyscan.toml"
[analysis]
exclude = ["storybook-static", "src/generated/**"]
```

Then confirm the file count matches reality:

```console
$ polyscan analyze --format text src/ | head -1
Analyzing 214 files...

$ find src -name '*.ts' -o -name '*.tsx' | wc -l
214
```

Those two numbers should agree, apart from anything your `.gitignore` excludes. If they do not, a pattern is over-matching.

### 2. Point polyscan at the source root

Analyze `src/` rather than the project root. This keeps build output, configuration files, and scripts out of the analysis without needing patterns for them, which is what lets you keep the list in step one short.

```bash
polyscan analyze src/
```

Pass the whole source root rather than a subdirectory. The unused-export analysis compares imports against exports across the analyzed files only, so running it on `src/components/` alone reports every component as unused, because the importers in the rest of `src/` were never read.

### 3. Raise the complexity thresholds

Component code accumulates conditional rendering, and each `&&`, `||`, `??`, and `?:` counts toward cyclomatic complexity. A React component that is entirely readable can score 12 to 15 on that measure. Thresholds of 12 and 24 rather than the default 9 and 19 give a truer picture.

```toml title=".polyscan.toml"
[complexity]
low_threshold = 12
medium_threshold = 24
```

### 4. Gate on critical findings first

An exported symbol that no analyzed file imports produces a warning-level finding. In a library, or in any project analyzed one directory at a time, that describes most of your public API, so a CI gate should start by counting only the critical findings. `polyscan check` does this:

```bash
polyscan check --select deadcode src/
```

Tighten the gate once the first round of fixes has landed. The [CI/CD page](../integrations/ci-cd.md) has complete jobs.

## Monorepos

There is no workspace-aware mode. Run polyscan once per package:

```bash
for pkg in packages/*/; do
  polyscan analyze --format json "$pkg/src" 2>/dev/null \
    | jq -e '.summary.critical_dead_code == 0' || exit 1
done
```

Because config discovery walks upward from the analyzed path, each package can carry its own `.polyscan.toml` and use a root file when it has none. The nearest file wins, and files are not merged. The [monorepo example](../configuration/examples.md#monorepo) shows the layout.

Cross-package imports usually go through a workspace alias such as `@myorg/core`, which polyscan does not resolve, so a per-package run cannot see them. Run `polyscan analyze packages/` for the combined view and per-package runs for the gates.

## Frameworks

### Next.js

polyscan knows the file conventions of Next.js. Inside a file under a directory named `app` and named after an App Router convention, such as `page`, `layout`, `route`, `global-error`, `sitemap`, or `opengraph-image`, the default export is exempt from the unused-export warning, as are the framework's reserved names such as `metadata`, `generateStaticParams`, and `revalidate`. In `route` files the HTTP verb exports are exempt too. Under a directory named `pages`, the default export of every file is exempt, along with the Pages Router names `getStaticProps`, `getStaticPaths`, `getServerSideProps`, and `config`. The exports that Next.js reads from `middleware`, `proxy`, `instrumentation`, and `instrumentation-client` files are exempt when the file sits in the same directory as the `app` or `pages` directory. The [Next.js example](../configuration/examples.md#react-or-nextjs-application) lists every file and export.

Add `.next`, `.vercel`, and `.turbo` to your exclude list.

### Tool config files

A tool such as ESLint, Vitest, or Tailwind CSS loads its config file by name, so nothing in your code imports it. polyscan treats a file as a config or setup file when `config` or `setup` is one of the dot-separated parts of its name, as in `next.config.ts`, `eslint.config.mjs`, and `vitest.setup.ts`. The default export of such a file is exempt from the unused-export findings, and the file is never reported as an orphan. Its other exports are checked like those of any file.

### Astro

polyscan does not analyze `.astro` files, but the dead code analysis reads the imports of each component script, which is the TypeScript between the two `---` lines at the top of the file. It also reads the imports of each `<script>` element of the template that has no attribute, because Astro bundles such an element as a module. An export that only a component imports is therefore not reported as unused, and a file that only a component imports is not an orphan. A `<script>` element with an attribute, such as `is:inline` or `type="application/ld+json"`, is not a module and is not read.

Astro reads several exports because of the location of the file that holds them. In a directory named `src` that holds an `.astro` file, these exports are exempt from the unused-export findings:

- In the files under `pages`: the HTTP method handlers `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`, and `ALL`, and `prerender`, `getStaticPaths`, and `partial`.
- In `middleware` or `middleware/index`: `onRequest`.
- In `content.config` or `content/config`: `collections`.
- In `actions/index`: `server`.

When a component cannot be read, for example because the closing `---` line of its component script or the closing tag of a `<script>` element is missing, the cross-file checks do not run, as with any file that cannot be parsed.

Add `.astro` to your exclude list.

### Nuxt and Vue

Add `.nuxt` and `.output` to your exclude list. Only the `.ts` and `.js` files are analyzed, since `.vue` files are not parsed.

### Node backends

Express and Fastify projects usually have a `routes` directory, which jscan versions up to 0.9.0 removed from the analysis; polyscan reads it normally. Relative imports are common in backend code, so the dependency graph tends to be accurate here.

## See also

- [Configuration examples](../configuration/examples.md) for complete files
- [Reading the dependency graph](dependency-graph.md) for what the coupling metrics mean
- [CI/CD integration](../integrations/ci-cd.md) for pipeline setups
