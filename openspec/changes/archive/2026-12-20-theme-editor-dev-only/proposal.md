## Why

Every build loads the theme editor at startup. It evaluates `theme-editor.tcl` from the data directory and is told to treat the working directory as the source repository it saves Tcl files into (finding F10 in `docs/security-review.md`). Its menu item is shown only in unreleased builds, but the code is always loaded and running. It is a development tool that is not yet trusted, and it adds code that runs and writes files in every release. Decision D10: it does not ship in releases.

## What Changes

- The theme editor's Go code and its Tcl script are built only with the `themeeditor` build tag. A build without the tag, including every release, contains neither.
- Without the tag, the GUI does not load the theme editor, create its frame or offer its menu item.
- `./manage.sh build` passes the tag, so development builds keep the editor. `release.sh` does not.
- The Tcl test scripts in `bw/ui/tcl-tk/tests` are no longer embedded in the binary or installed into the data directory. They still run from the source tree.

## Capabilities

### New Capabilities

- `bw/theme-editor`: the theme editor exists only in development builds.

### Modified Capabilities

None.

## Impact

- `bw/ui/gui.go`:
  - the `//go:embed` of `tcl-tk`
  - `configure_embedded_theme_editor`
  - the theme editor menu item
  - the theme editor frame in the main window
- New `bw/ui/theme_editor.go` (`themeeditor` tag) and `bw/ui/theme_editor_off.go` (without it). The editor's script is evaluated from the binary and no longer installed into the data directory.
- `manage.sh`: `build` and `build.all` pass `-tags themeeditor`.
- `release.sh` is unchanged; a test checks that its build command has no `themeeditor` tag.
- `./manage.sh test` runs the Go tests both with and without the tag.
