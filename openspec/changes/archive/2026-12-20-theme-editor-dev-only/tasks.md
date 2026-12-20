## 1. Tests first

- [x] 1.1 Write a failing Go test, built without tags, that `TCLTK_FS` contains no `theme-editor.tcl` and no `tests/` directory
- [x] 1.2 Write a failing test that reads `release.sh` and fails when its `go build` command passes a `themeeditor` tag, and passes otherwise

## 2. Split the theme editor out

- [x] 2.1 Change the `//go:embed` in `bw/ui/gui.go` to list the `*.tcl` files, `scripts` and `COPYRIGHT.txt` of `tcl-tk/tablelist7.6`, then `tcl-tk/tablelist-patches` and `tcl-tk/ttk-themes`
- [x] 2.2 Move the theme editor code (`configure_embedded_theme_editor`, its frame and its menu item) from `gui.go` into `bw/ui/theme_editor.go` with `//go:build themeeditor`, embedding `tcl-tk/theme-editor.tcl` there
- [x] 2.3 Add `bw/ui/theme_editor_off.go` with `//go:build !themeeditor`, defining the same hooks as no-ops that report the editor absent
- [x] 2.4 Evaluate the editor's script from the embedded file, so it is never written to the data directory
- [x] 2.5 Write a test with the `themeeditor` tag that the editor's script is embedded and its menu item is offered in an unreleased build
- [x] 2.6 Make `parade.tcl` find `parade-overrides.tcl` in its own directory, and stop the editor changing the process's working directory. Every build ran the editor's `cd` before, which hid that the theme read the file relative to the working directory

## 3. Build scripts

- [x] 3.1 Make `./manage.sh build` and `build.all` pass `-tags themeeditor`, and make `./manage.sh test` run the `bw/ui` tests with and without the tag
- [x] 3.2 Note in `README.md` that the theme editor needs `-tags themeeditor` or `./manage.sh build`

## 4. Finish

- [x] 4.1 Run `./manage.sh test` with `DISPLAY` unset and the `revive` linter, and fix any failures
- [x] 4.2 Build like `release.sh` does, without the tag, and confirm with `strings` that `theme_editor::create_embedded_editor` is absent. Run that build to confirm it starts with no theme editor menu item or `theme_editor` namespace
- [x] 4.3 Add a CHANGELOG entry and commit
