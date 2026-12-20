# bw/gui-text-safety Specification

## Purpose
Keeps text from outside the application, such as addon names, descriptions and file names, as data when the GUI shows it, so that text can never run commands or crash the GUI.

## Requirements

### Requirement: Text is displayed, never evaluated

Every text value the GUI shows SHALL be displayed exactly as given, whatever characters it contains. This covers table cells, both when a row is inserted and when it is redrawn, and also labels, dialogs, menus, choice lists, tab titles and form fields. Tcl and Tk metacharacters (`{`, `}`, `[`, `]`, `$`, `\`, `"`, `;`, `#`, newlines) SHALL NOT be interpreted.

#### Scenario: Brace escape in a redrawn row

- **WHEN** a result whose description is `x}} ; set ::pwned 1 ;#` is shown in a table and its row is then redrawn
- **THEN** the cell shows `x}} ; set ::pwned 1 ;#`
- **AND** no Tcl variable `::pwned` exists

#### Scenario: Command substitution in an inserted row

- **WHEN** a result whose name is `[exec true]` is inserted into a table
- **THEN** the cell shows `[exec true]`

#### Scenario: Variable reference in a dialog

- **WHEN** a dialog's message is `$::env(HOME)`
- **THEN** the dialog shows `$::env(HOME)`

#### Scenario: Name with metacharacters

- **WHEN** a result named `a} ; b {c`, such as a file name, is shown in a table
- **THEN** its row shows `a} ; b {c`, both when inserted and when redrawn

### Requirement: Invalid UTF-8 is shown, not fatal

Text that is not valid UTF-8 SHALL be shown with each run of invalid bytes replaced by one U+FFFD. A NUL character SHALL also be replaced by U+FFFD. It SHALL NOT stop the application or prevent other rows from being shown.

#### Scenario: Latin-1 byte in a description

- **WHEN** a result's description is the bytes `caf\xe9` and its row is inserted and redrawn
- **THEN** the cell shows `caf�`
- **AND** the application keeps running

### Requirement: Unescaped script evaluation is marked

A toolkit function that evaluates its input as script without escaping SHALL have a name starting with `Unsafe`. Its documentation SHALL say why it is unsafe. Every call to an `Unsafe` function from the application SHALL run a script built only from constants, numbers, identifiers the toolkit generated, files embedded in the application, and text passed through the toolkit's quoting. A comment starting `unsafe:` on the line above the call SHALL say which.

#### Scenario: Searching for unsafe calls

- **WHEN** the application's source is searched for calls to functions named `Unsafe*`
- **THEN** each call found has an `unsafe:` comment on the line above stating why its input is safe
