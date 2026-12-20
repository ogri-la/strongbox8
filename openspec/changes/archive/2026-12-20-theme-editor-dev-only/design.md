## Context

See proposal.md for the motivation.

- `bw/ui/gui.go:33` embeds `tcl-tk/*`, a pattern that includes `theme-editor.tcl` and `tests/`. `install_scripts` copies everything embedded into `DataDir()/tcl-tk` at each start.
- `configure_embedded_theme_editor` runs at every start: it evaluates `theme-editor.tcl`, changes the interpreter's directory and launches the editor into a frame of the main window.
- The menu item is added only when `core.Debug()` is true, which means `VERSION == "unreleased"`.
- The theme editor saves into `<working directory>/bw/ui/tcl-tk/ttk-themes/parade/parade-overrides.tcl`. `parade-overrides.tcl` itself is part of the theme and is loaded in every build.

## Goals / Non-Goals

**Goals:**

- A release binary contains no theme editor code or script, which can be checked.
- Developers keep the editor with `./manage.sh build`.

**Non-Goals:**

- Improving or replacing the theme editor.
- Changing the parade theme or `parade-overrides.tcl`.

## Decisions

### Excluded unless the `themeeditor` tag is given

The theme editor is built only with `-tags themeeditor`, so a plain `go build` gives a binary without it. Releases are safe even if `release.sh` is changed or a release is built by hand.

- Alternative considered: a `noThemeEditor` tag that only `release.sh` passes. Rejected: forgetting the tag would ship the editor again.
- Alternative considered: deciding at runtime with `core.Debug()`. Rejected: the code and script would still be in the binary.

### Embed only the runtime directories

The `//go:embed` lists the runtime files explicitly: the `*.tcl` files, `scripts` and `COPYRIGHT.txt` of `tcl-tk/tablelist7.6`, then `tcl-tk/tablelist-patches` and `tcl-tk/ttk-themes`. A second `//go:embed tcl-tk/theme-editor.tcl` sits in `theme_editor.go`, which has the build tag. The editor's script is evaluated from the embedded file, so it is never written to the data directory and cannot be changed there.

### The editor's hooks become two small functions

`theme_editor.go` (with the tag) and `theme_editor_off.go` (without it) each define:

- whether the editor is built in (`THEME_EDITOR_BUILT_IN`);
- the editor's embedded script (`theme_editor_scripts`);
- creating the editor's frame (`new_theme_editor_frame`);
- launching the editor (`configure_theme_editor`);
- the menu items (`theme_editor_menu_items`).

`gui.go` calls these hooks rather than the theme editor code directly. The theme editor code moves out of `gui.go` into `theme_editor.go`.

### Tests

- A Go test, built without the tag, checks that `TCLTK_FS` has no `theme-editor.tcl` and no `tests/`, and that the hooks report the editor absent.
- A test with the tag checks the opposite.
- A test reads `release.sh` and fails if its `go build` command passes `themeeditor`.
- `./manage.sh test` runs the `bw/ui` tests both with and without the tag.
- During apply, `strings` on a release-style build confirms that `theme_editor::create_embedded_editor` is absent.

### The theme finds its overrides itself

`parade.tcl` read `parade-overrides.tcl` relative to the working directory. Every build launched the theme editor, whose launch script changed the process's working directory to the theme's directory, so the problem never showed. `parade.tcl` now records its directory while it is sourced, and the editor no longer changes the working directory. A Tcl `cd` changes the working directory of the whole process, including Go code and tests.

## Risks / Trade-offs

- [Developers using plain `go build` lose the editor] → `./manage.sh build` passes the tag, and the README says so.
- [Code that reads the theme editor frame without the tag] → The hooks own the frame; `gui.go` is checked for remaining references.
