---
---

# Go Library

The `github.com/hay-kot/scaffold/sdk` package loads, resolves and renders scaffolds from Go code, without a terminal, a disk or hooks. Use it when you want your own UI on top of a scaffold, for example a web form that collects the answers and shows the rendered files.

```bash
go get github.com/hay-kot/scaffold
```

The package only imports the template engine and the scaffold loader. It does not pull in the terminal UI, the CLI framework, git, or `os/exec`, and a test keeps it that way.

## Loading a Scaffold

`sdk.Load` takes any `fs.FS` with a `scaffold.yaml` at its root: `os.DirFS`, an `embed.FS` through `fs.Sub`, an `fstest.MapFS`, or your own database-backed filesystem.

```go
tmpl, err := sdk.Load(os.DirFS("path/to/scaffold"))
if err != nil {
    // Every structure problem, joined with errors.Join.
    return err
}
```

`Load` checks more than the CLI does before it asks anything: each question must have a known prompt type and a unique name, select options can't be empty, regular expressions must compile, and `when` and `computed` templates must parse. That makes it a good fit for validating a scaffold someone just edited.

### Options

| Option | Effect |
| --- | --- |
| `sdk.WithFuncs(template.FuncMap)` | Adds template functions. A function with a built-in name replaces it. |
| `sdk.WithUnsafeFuncs()` | Keeps `env`, `expandenv`, `expandEnv` and `getHostByName`. They are removed by default, so a template can't read the host's environment or network. |
| `sdk.WithLogger(*slog.Logger)` | Receives template and render logs. They are discarded by default. |
| `sdk.WithStrictPresetKeys()` | Makes `CheckPresets` report a preset key that names no question. See [Checking Presets](#checking-presets). |
| `sdk.WithLimits(sdk.Limits)` | Bounds each render: `MaxSteps`, `MaxOutputBytes` and `Timeout`. See [Limits](#limits). |

## Describing the Questions

`Schema()` returns the questions as plain data that encodes to JSON, grouped the way the CLI asks them.

```go
schema := tmpl.Schema()
for _, group := range schema.Groups {
    for _, q := range group.Questions {
        fmt.Println(q.Name, q.Kind, q.Default)
    }
}
```

Each question has a `Kind`:

| Kind | Answer type | Scaffold prompt |
| --- | --- | --- |
| `input` | `string` | `message` |
| `text` | `string` | `message` with `multi: true` |
| `confirm` | `bool` | `confirm` |
| `select` | `string` | `message` with `options` |
| `multiselect` | `[]string` | `message` with `options` and `multi: true` |
| `list` | `[]string` | `message` with `loop: true` |

`Default` is what the CLI records when the user leaves a question as it is. A select without a valid default gets its first option. `Required`, `Min`, `Max`, `Pattern` and `PatternHint` come from the question's `validate` block. A group with a `when` condition has `Conditional: true`.

For a scaffold with a `{{ .Project }}` style root directory, `NeedsName` is true and the first group holds a required `Project` question, like the name prompt in the CLI.

## Resolving Answers

`Resolve` does everything except rendering. Call it whenever the answers change to find out which groups to show and which fields have errors.

```go
res, err := tmpl.Resolve(map[string]any{
    "trip_name":  "Portland",
    "start_date": "2026-09-24",
    "activities": []any{"Backpacking"},
})
if err != nil {
    // Only when the answers are valid and a computed value fails to render.
    return err
}

res.Visible  // names of the visible groups
res.Answers  // every answer, with defaults filled in and types coerced
res.Computed // computed values, or nil while there are errors
res.Errors.Fields // question name -> message
```

`Resolve` follows the CLI:

- A missing answer gets its default, also when its group is hidden. Computed values can rely on that.
- `when` conditions are evaluated against the answers, as in the interactive prompts.
- Only visible questions are validated, with the same `validate` rules.

Answers are coerced to the question's type, so JSON request bodies and presets both work: numbers and bools become strings, `"true"` and `"false"` become bools, and a single string becomes a one-entry list. A select answer that is not one of the options is an error.

## Rendering

`Render` resolves the answers and then renders every file into memory.

```go
result, err := tmpl.Render(ctx, answers)

var verr *sdk.ValidationError
if errors.As(err, &verr) {
    // verr.Fields has the same messages as Resolve.
}

for _, f := range result.Files {
    fmt.Println(f.Path, len(f.Data))
}

md := result.Find("**/*.md") // doublestar pattern
fsys := result.FS()          // fs.FS for fs.WalkDir
result.Post                  // the rendered post message
```

The rendered files match what `scaffold new` writes, with a few differences:

- Hooks never run.
- `inject` entries are skipped, because they edit files that already exist in an output directory.
- Render stops at the next template step when `ctx` is done.

A `Template` is safe for concurrent use, so you can load a scaffold once and render it from many requests.

### Limits

`Render` checks `ctx` and its limits at every template step: each execution of a file, path, `when`, computed value, partial or `{{ template }}` call, and each `range` iteration. A loop inside one file stops when `ctx` is done or a limit is reached.

```go
tmpl, err := sdk.Load(fsys, sdk.WithLimits(sdk.Limits{
    MaxSteps:       100_000,
    MaxOutputBytes: 1 << 20,
    Timeout:        2 * time.Second,
}))

_, err = tmpl.Render(ctx, answers)
if errors.Is(err, sdk.ErrLimitExceeded) {
    // the template did too much work
}
```

Each limit counts per call to `Render`, and per preset in `CheckPresets`. A zero field means no limit, and there are no limits by default. A `Timeout` gives `sdk.ErrLimitExceeded`; a done `ctx` gives `ctx.Err()`.

Limits don't bound one call of a function that builds a big value. `{{ repeat 1500000000 "x" }}` or `{{ until 30000000 }}` allocate before the next step. If people you don't trust write the templates, replace those functions through `sdk.WithFuncs` with versions that cap their counts, and put a concurrency limit in front of `Render` and `CheckPresets`. `Resolve` takes no `ctx`, but it runs `when` and computed values within the same limits. Partials may nest 64 deep; a partial that calls itself fails with an error.

## Checking Presets

`CheckPresets` renders every preset and reports the ones that fail or whose output contains `<no value>`, the text Go templates print for a missing key. It's the library version of the [AST testing](./testing-scaffolds.md) approach, and a cheap check to run before saving an edited scaffold.

```go
for _, perr := range tmpl.CheckPresets(ctx) {
    fmt.Println(perr) // preset "winter": <no value> in list.md line 12
}
```

Presets go through `Render`, so a preset that leaves a question out gets its default. `scaffold new --no-prompt --preset` leaves that key missing instead. In project mode, a preset with no `Project` renders as `scaffold-check` (`sdk.CheckProjectName`), where the CLI makes up a random name.

With `sdk.WithStrictPresetKeys()`, `CheckPresets` also reports each preset key that names no question, so a typo such as `nme: x` fails the check instead of testing the default. Each one comes as a `PresetError` that wraps `*sdk.UnknownPresetKeyError`:

```go
var kerr *sdk.UnknownPresetKeyError
if errors.As(perr, &kerr) {
    fmt.Println(perr.Preset, kerr.Key) // winter nme
}
```

Strict keys are off by default, because a template can read a preset key that has no question through `.Scaffold`.
