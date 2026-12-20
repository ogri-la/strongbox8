# bw/theme-editor Specification

## Purpose
Keeps the theme editor, a development tool that evaluates Tcl and writes source files, out of release builds while leaving it available to developers.

## Requirements

### Requirement: The theme editor exists only in development builds

A build made without the `themeeditor` build tag SHALL NOT contain the theme editor's script or code. At startup it SHALL NOT load the theme editor, create its frame or offer its menu item. A build made with the tag SHALL behave as before: the theme editor is loaded and offered in the menu of unreleased builds. Release builds SHALL be made without the tag.

#### Scenario: Release build

- **WHEN** the application is built as a release
- **THEN** the binary does not contain the text of `theme-editor.tcl`
- **AND** the installed `tcl-tk` directory has no `theme-editor.tcl`
- **AND** no `theme_editor` namespace exists in the running interpreter

#### Scenario: Development build

- **WHEN** the application is built with `./manage.sh build`
- **THEN** the theme editor is loaded and the menu offers it

### Requirement: Only runtime scripts are installed

The Tcl files installed into the application's data directory SHALL be only the scripts the application loads at runtime and the tablelist copyright notice. Test scripts, and the tablelist demos and documentation, SHALL NOT be embedded or installed.

#### Scenario: Tests not installed

- **WHEN** the application starts
- **THEN** the installed `tcl-tk` directory has no `tests` directory
