## Why

Text from catalogues, host APIs, `.toc` files and file names is shown in the GUI through the `atk` fork. `Tablelist.RowConfigureText` splices that text, unescaped, into a Tcl script that is then evaluated. A `}` in an addon's description or `.toc` notes can therefore end the script's brace group and run any Tcl command, including `exec` (finding F1 in `docs/security-review.md`). The startup update check redraws every installed addon's row, so a malicious `.toc` would run commands at each launch without user action. Separately, atk's `Quote` panics on any invalid UTF-8 byte, so a single Latin-1 byte in a `.toc` crashes the GUI at every startup (F2).

A one-off fix to `RowConfigureText` leaves the other ways text reaches Tcl unchecked. The fix has to apply to the whole interface (decision D1).

## What Changes

- The interface of the `atk` fork is safe by default. Every exported function treats its string arguments as unescaped data and passes them to Tcl so they cannot be evaluated.
- A function that evaluates its input as Tcl script is named `Unsafe*`, and its doc comment says why. The raw script functions on the interpreter (`Eval`, `EvalAsString`, `EvalAsInt`, `EvalAsStringList` and similar) become `UnsafeEval*`. **BREAKING** for callers of the atk fork.
- `Tablelist.RowConfigureText` and `Tablelist.RowConfigure` escape their values, as do all other exported functions found to splice strings into scripts.
- atk converts every string to valid UTF-8 before it reaches Tcl. `Quote` no longer panics on invalid bytes (decision D2, atk side).
- bw stops calling raw `Eval` with scripts built from data. Where atk lacks a typed method that bw needs, one is added. Every remaining `Unsafe*` call in bw or strongbox runs a script built only from constants and generated identifiers, and says so in a comment.
- Regression tests show that Tcl metacharacters and invalid UTF-8 in cell text are displayed verbatim.

## Capabilities

### New Capabilities

- `bw/gui-text-safety`: text shown by the GUI is displayed as given and never evaluated. Invalid UTF-8 is shown with replacement characters, not a crash. Calls that evaluate unescaped script can be found by name.

### Modified Capabilities

None.

## Impact

- The `atk` fork (`github.com/torkus/atk`), on branch `security-pass` in this worktree's `atk` clone:
  - `tk/tablelist.go`, `tk/quote.go` and `tk/interp/interp_unix.go`
  - `tk/interp/interp_windows.go`
  - every exported function that builds a script from string arguments
- `bw/ui/gui.go` and `bw/ui/gui_form.go`: the call sites of raw `Eval`.
- This branch builds only against the atk `security-pass` branch. `./manage.sh setup` clones atk `master`, so the atk work must be published before this branch is merged.
- Tests: atk tests for escaping and UTF-8; Xvfb integration tests in `bw/ui`.
- No new dependencies.
