# Development style (DEV-SPEC)

Rules for changing ailter. They apply to every change to the code, docs, scripts and configuration, whoever makes it. There are no separate rules for any author. The product behavior is described in [SPEC.md](SPEC.md), the user guide is [MANUAL.md](MANUAL.md).

## 1. Code

### Types
- Use typed constants for every closed set of values: entity names, actions, modes, labels, well-known keys. Declare `type X string` (or an integer type) and `const` values of it; do not pass bare string literals around.
- Use typed arguments and results in function signatures: a function that takes an entity name takes the named type, not `string`. Convert from plain strings (config text, flags, environment, JSON) once, at the boundary, and validate there.
- Prefer small named types and structs over `string`/`bool`/`int` parameter lists and over `any`/`map[string]any`, unless the data is genuinely dynamic (config JSON before it is parsed).
- A string literal that is part of the config format or the user-facing text stays a literal only where it is defined; everything else refers to the constant.

### DRY
- One source of truth for every list, table, set of names, default value and port. Everything else is generated from it or checked against it by a test.
- Look for an existing enumeration before adding a list: `modules.Catalogue()`, the exclusion table, `internal/config/starter_providers.json`, `scripts/build.sh targets`. Put new per-item data (a description, an example) as a field next to the item, as `Spec.Doc` and `Spec.ExampleParams` do.
- Where a copy cannot be removed (shell and PowerShell scripts, the Inno installer, tables in the docs), add a test or a check that compares it with the source, so a drift fails the build. Do not add a second hardcoded list in a test only to mirror the source.
- The linter `goconst` reports repeated string literals, in tests too; fix them with a named constant instead of silencing the report. Tests use the typed constants, not literals that duplicate them.

### Tests
- Test the public API of a package from an external test package (`package abc_test`). Use an internal test file (`package abc`) only when a test needs unexported code that cannot be reached otherwise, and keep such files small.

### Style
- `gofmt`, `go vet` and `golangci-lint` must be clean (`.golangci.yml`). Errors are handled or ignored on purpose, as listed there.
- Comments explain why, not what. New text in code and docs is plain: no em or en dashes (use a hyphen, comma or colon), no emojis.
- A new entity is one Go file plus a catalogue entry (see MANUAL, "Adding an entity"). Fill `Doc`, and `ExampleParams` when the defaults are not a useful example.

## 2. Configuration changes

When the configuration behavior changes (fields, precedence, paths, starter config, installers), update in the same change:
- [SPEC.md](SPEC.md) and the Configuration part of [MANUAL.md](MANUAL.md) and its Russian mirror;
- the starter config generator (`internal/config/starter.go`) and its tests;
- the scripts and installers that read or create the config (`scripts/install.sh`, `scripts/install.ps1`, `installer/ailter.iss`);
- the notes of the config logic, where they are kept.

The starter config is generated: its provider entries come from `starter_providers.json`, its `modules` and `exclude` examples from the module catalogue. Do not hand-edit those lists.

## 3. Documentation

- English is the source: `README.md`, `docs/MANUAL.md`, `docs/FAQ.md`. `README.ru.md`, `docs/MANUAL.ru.md` and `docs/FAQ.ru.md` mirror them. Change both in the same commit: same headings order, tables, code blocks and identifiers; when a heading is renamed, fix the anchors in both READMEs.
- `docs/SPEC.md` and this file are English only. The program output is not localized.
- Every config example in the docs must load: check JSON examples with `ailter serve -check -config <file>`.

- [HISTORY.md](HISTORY.md) records the key changes (user-visible behavior, config format, installers, architecture). Add an entry under "Unreleased" in the same change; the release moves it under the version heading.

## 4. Checks before a commit

```
gofmt -l .
go vet ./...
GOOS=windows go vet ./...
go test -count=1 -race ./...
golangci-lint run
```

`task check` and `task test:windows` (Windows tests from WSL) wrap these. Shell scripts: `sh -n scripts/install.sh`. Search the changed files for em and en dashes.

## 5. Git and releases

- Commit message: `[<branch>] Short title`, where `<branch>` is the part of the branch name after the last `/` (the `check-commit` workflow compares them). Do not add attribution lines.
- A pull request is squash-merged with the title `[<branch>] Title (#N)`.
- Release: merge, `auto-version.yml` creates the tag (patch bump; the label `release:minor` or `release:major` changes it, `release:skip` avoids it), `release.yml` builds a draft, then publish the draft.
- Before a release, verify that the docs match the code: run every config example, and compare commands, flags, environment variables, ports, paths and tables with `ailter help`, the scripts, the Taskfile and `starter_providers.json`. Fix the stale parts before tagging.
- Do not push, force-push, merge, tag, release or delete branches without being asked.
