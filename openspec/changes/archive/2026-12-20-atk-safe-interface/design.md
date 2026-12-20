## Context

See proposal.md for the motivation, and `docs/security-review.md` (F1, F2, D1, D2) for the findings.

- atk builds Tcl scripts with `fmt.Sprintf` and evaluates them with a package-private `eval`. There are 267 `Sprintf` interpolations in `atk/tk`. Most interpolate numbers, booleans or identifiers atk generated itself (widget paths, action IDs).
- atk already has a safe pattern, used by `Label.SetText`, `Window.SetTitle`, `MessageBox`, `ComboBox.SetValues`, `ListBox.SetItems`, `Menu.AddAction` and widget creation: put the value into a Tcl variable with `setObjText`/`setObjTextList` (`Interp.SetStringVar`/`SetStringList`) and refer to it as `$atk_tmp_*`. Tcl substitutes a variable reference as a single word without parsing its value again.
- `Quote` writes a double-quoted Tcl word and escapes `{}[]"$\` and non-printable characters. The invalid-byte branch (`quote.go:34-38`) indexes `lowerhex[0xFFFD>>4]` and panics.
- bw calls `tk.MainInterp().Eval*` directly at about 25 sites in `bw/ui/gui.go`. Most interpolate widget IDs, row keys or numbers; a few evaluate constant scripts or files shipped in the binary.
- atk has separate interpreter implementations for Unix (cgo) and Windows (DLL calls). The Windows one cannot be run here.

## Goals / Non-Goals

**Goals:**

- Every exported atk function is safe for any string argument, unless its name starts with `Unsafe`.
- A string reaching Tcl through atk is valid UTF-8.
- bw ends with a short list of `Unsafe*` calls, each with a comment saying why its input is safe.

**Non-Goals:**

- Sandboxing the Tcl interpreter, for example with a safe interpreter or by removing `exec`. Tablelist and the theme need a full interpreter.
- Changing how Tk 8.6 draws characters above U+FFFF. The old `Quote` replaced them with U+FFFD only when Go did not consider them printable; the new `Quote` passes all of them to Tcl unchanged, and a test shows an emoji in a row.
- Sending the atk changes to the original upstream project.

## Decisions

### Quoting, and variables where they already exist

Each value placed in a script passes through one of four functions, each returning one Tcl word:

- `Quote`: the text
- `QuoteList`: a `[list ...]` of texts
- `QuoteValue`: any value, as `fmt.Sprint` formats it
- `QuoteOption`: the option name `-key`

The functions that already passed text through Tcl variables (`$atk_tmp_*`) keep doing so, and `RowConfigureText` now passes the row's values as a list variable. Functions that build script fragments for others are named `quote_*`, so a fragment's name says it is safe to place in a script.

- Quoting was chosen over variables for most functions because a variable cannot be used for an option name, and many functions build several values into one command.

- Alternative considered: a new `Tcl_EvalObjv` path that passes arguments as separate objects. It is the most robust design, but needs new cgo code on Unix and new DLL bindings on Windows, and the Windows side cannot be tested here. The variable pattern already exists in both implementations.

### All text is converted to valid UTF-8 first

`interp.TclText` replaces each run of invalid bytes, and each NUL, with U+FFFD. `Quote`, `SetStringVar`, `AppendStringVar`, the list setters, `NewStringObj` and `UnsafeEval*` on both interpreters apply it, so every way text reaches Tcl is covered. Error text returned from Go callbacks, and variable, command and image names, are not converted: they are passed as C strings, so no crash results, and the names are chosen by code, not by input. The invalid-byte branch of the old `Quote` is removed. `Quote` moved into package `interp`, and `tk.Quote` calls it.

- `TclText` allocates only when the input is invalid or holds a NUL.
- NUL is replaced as well: C strings end at a NUL, and the Windows interpreter returned nil for any string holding one.
- Alternative considered: writing the invalid byte as `\xNN`. Tcl reads `\xNN` as the character U+00NN, not the byte, so the displayed text would change silently.

### The `Unsafe` prefix marks script evaluation, not escaping style

The interpreter's raw script functions are renamed:

- `Eval` becomes `UnsafeEval`.
- `EvalAsString` becomes `UnsafeEvalAsString`.
- `EvalAsInt`, `EvalAsStringList` and the other `EvalAs*` variants follow the same pattern.

The package-private `eval` helpers inside atk keep their names: the rule covers atk's interface, and private helpers are reviewed with the functions that call them.

Exported functions that take a string meant as Tcl code are renamed `Unsafe*` as well, rather than being given an escaping that would break them: `Tablelist.LabelCommand` and `LabelCommand2` become `UnsafeLabelCommand` and `UnsafeLabelCommand2`.

### The audit is a test

`tk/internal/scriptaudit` parses package `tk` and fails when a function, exported or not, places free text in a script. Free text is any parameter or struct field whose type is not a number or a boolean, and the values derived from it. A value is safe when it passes through a `Quote*` or `quote_*` function, a variable setter or `strconv`, or is an atk-generated id. Functions named `Unsafe*` are skipped, and three functions that build ids or debug text are allowed by name.

The test found 94 functions on atk `master`. `atk/SECURITY.md` lists them with the outcome for each, and the limits of the audit.

Identifiers such as Tablelist row keys and column indexes are passed through `Quote` too, which is harmless for `k12` or `3` and removes the need to prove where a key came from.

### bw gets typed methods instead of raw scripts

Each bw `Eval*` call that interpolates data is replaced with an atk method that does the job: `Tablelist.RowCGet`, `CellCGet`, `CellConfigure`, `ColumnCGet`, `ChildKeys` and `TreeColumnIndex`, and `Menu.SetEntryState` and `OnPostCommand`. Calls that run a constant script, a script read from the binary's embedded files, or a script built only from atk-generated identifiers, integers and quoted text stay, renamed `Unsafe*`, each with an `unsafe:` comment saying why.

`gui.go:2352` (`source` with `tk.Quote` of a path) and the theme editor launch are examples of calls that stay.

### Tests

- **atk, pure:** a property test that for arbitrary byte strings `s`, evaluating `set x <Quote(s)>` and reading `x` back gives `TclText(s)`. Fuzz `Quote` with the same check.
- **atk, Tk:** each `Tablelist` and `Menu` method is called on a recording Tcl proc with metacharacter payloads, and the test compares the exact arguments it received. Other functions are checked by reading the value back from a real widget. They run under Xvfb; `ATK_TEST_NO_WINDOW_MANAGER=1` skips the one assertion that needs a window manager.
- **atk, audit:** `tk/internal/scriptaudit`, which needs no display.
- `./manage.sh test` runs atk's tests.
- **bw:** Xvfb integration tests that insert and then redraw rows containing the payloads in the spec, and check the cell text and that `::pwned` does not exist.
- **Windows:** `GOOS=windows go vet` of atk and bw (and `go build` where cgo allows) as a gate, since the Windows interpreter cannot be run here.

## Risks / Trade-offs

- [Renaming `Eval*` breaks every caller of the fork] → The only callers are bw and atk's own tests, all changed here.
- [A function missed by the audit stays unsafe] → The audit is a test over every function in package `tk`, not a list made once. Its limits are recorded in `atk/SECURITY.md`. The bw tests exercise the atk functions bw uses with metacharacter payloads.
- [Quoting identifiers could change behaviour for options that expect a list] → Each such function is covered by an atk test under Xvfb.
- [Windows interpreter changes cannot be run] → They are limited to the UTF-8 conversion and to setting the library paths through variables, and checked by `GOOS=windows` vet and build.

## Migration Plan

- atk changes are committed to branch `security-pass` in this worktree's `atk` clone, which `.gitignore` excludes from strongbox2.
- The atk commits this branch needs are recorded in `docs/security-review.md`.
- Before this branch is merged, the atk branch must be published and `./manage.sh setup` must fetch that commit.
