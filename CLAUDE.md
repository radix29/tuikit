# CLAUDE.md

Context for Claude Code sessions on **tuikit**.

## What this is

tuikit is a widget/dialog/layout/chart library for terminal applications on
tcell v3. Module `github.com/radix29/tuikit`, Go 1.27, MIT license, no CGO.
It was extracted from goSSMS (sibling checkout `~/go/gossms`, which builds
against this tree through `replace github.com/radix29/tuikit => ../tuikit`).
tuikit itself builds against `~/go/gokit` through
`replace github.com/radix29/gokit => ../gokit` (commented out at v0.3.0, which
requires the tagged gokit v0.0.3; re-enable it to develop against local gokit,
and tag gokit before tuikit).

- `README.md` — package map, dependency direction, design principles, adding
  a control or a dialog. Read § Design principles before changing any control.
- `ARCHITECTURE.md` — threading, the mouse-gesture protocol, overlays, dialog
  and widget rules. Read § Mouse gestures before touching any `HandleMouse`.

## Rules that shape the code

- **Dependencies: the standard library, tcell v3, displaywidth and gokit's
  `slicex` and `textenc` — nothing else**, and nothing of any application. gokit is
  standard-library only; reach for another gokit package only by adding it to
  `allowedExternal` deliberately.
  `TestTuikitImportsOnlyItsDeclaredDependencies` and `TestTuikitLayering`
  (`core/imports_test.go`) enforce it and the one-way graph between packages.
- **Verify against real source, don't guess.** Check `go doc` or the module
  cache before writing a tcell call. tcell v3 has no `PollEvent`/`PostEvent`
  (`EventQ()` channel); the modifier accessor is `Modifiers()`.
- **Display width, never `len(s)`**, for column math: `core.DisplayWidth`,
  and `core/runecol.go` for rune-indexed text.
- One file per type or tight group per package, plus `common.go`/`doc.go`.
- The long "why" comments name shipped bugs a plausible simplification would
  bring back — not a cleanup target.
- tuikit is a library with users outside goSSMS: don't remove or narrow
  exported surface because goSSMS doesn't call it.

## Build & verify

```sh
go build ./... && go vet ./... && gofmt -l .
go test ./...
staticcheck ./...          # must stay clean; deadcode lists exported API, not a cleanup list
go test -race -count=1 ./<pkg>/...   # a change crossing goroutines
```

Green unit tests are not verification: build goSSMS against this tree and
drive the changed widget in its binary (`~/go/gossms/docs/testing.md`).

## Release docs

`CHANGELOG.md` (history, newest first, with a *Migrating* section for breaking
changes) and `RELEASE.md` (current release only: New / Fixes / Changes, short
bullets). Replace `RELEASE.md` wholesale each release; update README and
ARCHITECTURE for any new package or file.

## Repo hygiene

- Don't commit, amend, push or tag. The user does that.
- Check a path exists before writing to it.
