## 1. Setup

- [x] 1.1 Confirm `./manage.sh test` (with `DISPLAY` unset) passes on the current branch and keep the result as the baseline
- [x] 1.2 Confirm the `atk` clone is on branch `security-pass`, based on atk `master` `9a38abe`

## 2. atk: UTF-8 and `Quote`

- [x] 2.1 Write a failing atk test showing `Quote` panics on the bytes `caf\xe9`
- [x] 2.2 Write a property test and a fuzz test: evaluating `set x <Quote(s)>` and reading `x` gives `strings.ToValidUTF8(s, "�")` for arbitrary `s`
- [x] 2.3 Make `Quote` convert to valid UTF-8 first and remove the unreachable invalid-byte branch
- [x] 2.4 Convert to valid UTF-8 in `SetStringVar` and `SetStringList` in `interp_unix.go` and `interp_windows.go`, with a test on Unix

## 3. atk: audit and escaping

- [x] 3.1 List every exported function and method in `atk/tk` that interpolates a `string`, `[]string`, `any` or `fmt.Stringer` argument into a script, found by searching `Sprintf` format strings, and record the list in `atk/SECURITY.md`
- [x] 3.2 Write failing Xvfb tests for `Tablelist.RowConfigureText` and `Tablelist.RowConfigure` with the payload `x}} ; set ::pwned 1 ;#`, checking the arguments a recording Tcl proc receives and that `::pwned` does not exist
- [x] 3.3 Fix `RowConfigureText` (pass the row's values as a list variable) and `RowConfigure` (escape option values)
- [x] 3.4 Fix every other function on the list. Pass the value as a variable or through `Quote`, or rename the function `Unsafe*` with a doc comment when its argument is meant to be Tcl code. Record each outcome in `atk/SECURITY.md`
- [x] 3.5 Add Xvfb tests with metacharacter payloads for `ColumnConfigure`, `Notebook` tab text, cell configuration and any function changed in 3.4 that takes free text
- [x] 3.6 Rename the interpreter's raw script functions to `UnsafeEval`, `UnsafeEvalAsString`, `UnsafeEvalAsInt`, `UnsafeEvalAsStringList` and the other `Eval*` variants, with doc comments saying they evaluate their argument as script
- [x] 3.7 Run atk's tests under Xvfb, and `GOOS=windows go vet ./...` (plus `go build` where possible) for atk
- [x] 3.8 Commit to the atk `security-pass` branch

## 4. bw: call sites

- [x] 4.1 List every `tk.MainInterp().Eval*` call in `bw`, and the data each one interpolates
- [x] 4.2 Add typed atk methods for the calls that interpolate data (`RowCGet`, `CellCGet`, `CellConfigure`, `ColumnCGet`, `ChildKeys`, `TreeColumnIndex`, `Menu.SetEntryState`, `Menu.OnPostCommand`) using the safe pattern, with tests, and commit them to atk
- [x] 4.3 Replace those bw calls with the typed methods
- [x] 4.4 Rename the remaining calls to `Unsafe*`, each with a comment saying its script is built only from constants, embedded files, numbers or atk-generated identifiers
- [x] 4.5 Write a test in `bw/ui` that searches the bw and strongbox source for `Unsafe` calls and fails when one has no `unsafe:` comment on the line above

## 5. bw: integration tests

- [x] 5.1 Write Xvfb integration tests in `bw/ui`: insert and then redraw rows whose name and description are each payload in the `bw/gui-text-safety` spec, check each cell's text and that `::pwned` does not exist
- [x] 5.2 Write an Xvfb integration test that a row with the description bytes `caf\xe9` is inserted and redrawn without stopping the GUI, showing `caf�`
- [x] 5.3 Write an Xvfb integration test that a dialog message and a form label holding `$::env(HOME)` and `[exec true]` are shown verbatim

## 6. Finish

- [x] 6.1 Run `./manage.sh test` with `DISPLAY` unset, the `revive` linter and `GOOS=windows go vet` for bw, and fix any failures
- [x] 6.2 Run the application with an addons dir holding an addon whose `.toc` `Notes` is `x}} ; set ::pwned 1 ;#` and contains a Latin-1 byte, refresh it, and confirm the text is shown and nothing runs. Done as the `Test_main_gui` step "text from a .toc file is shown and never evaluated", so it stays as a regression test
- [x] 6.3 Record the atk commit hash in `docs/security-review.md`, add a CHANGELOG entry, and commit
- [x] 6.4 Move the audit into `tk/internal/scriptaudit`, which needs no display, and run atk's tests from `./manage.sh test`
