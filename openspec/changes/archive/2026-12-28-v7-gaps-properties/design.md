# Design

## Context

- Every tab already has a side panel, `details_widj`, hidden until a service's form is opened in it. Closing or submitting the form hides it.
- Each type of item in state was turned into JSON on 2026-12-28: all of them work, without code for any type. An addon with one directory and one release is 4.9 KB.
- Fields that are not exported do not appear, such as whether an addons dir is selected. A set is written in a different order each time.
- `core.SelectionGroups` returns the services for the selected results and whether each is enabled. The context menu is built from it.
- Reloading an addons dir rebuilds its rows under the same IDs. An addon's ID changes when strongbox first installs it.
- The rows of the log tab are not in state. `GUIUI.row_result` finds them.
- Strongbox opens an addons dir with `xdg-open`, which only exists on Linux.

## Goals / Non-Goals

**Goals:**

- One view for every type of item, that a provider gets without asking.

**Non-Goals:**

- A tidy summary of an addon. The columns of the installed tab are that.

## Decisions

### The raw data is the item's JSON

`core.RawData(item)` returns a tree of name, text and children, read from `json.Marshal(item)` with the order kept. It is a pure function. `Result` and `ItemInfo` do not change.

Names are those the item has: `addon-dir` for an addons dir, `InstalledVersion` for an addon. They are the names a developer sees, which suits raw data and bug reports.

Alternatives:

- `ItemMap`, the values of a row's columns. It is flat, and cannot show releases, directories or the addons sharing a directory.
- A new method for items to describe themselves. Every type would have to be written and kept up to date.

A list of plain values is shown on one row, sorted, because a set has no order of its own and would otherwise change on every redraw. A log message's row gets a `MarshalJSON`, as the fields of a row are not exported.

### The panel is redrawn from an ID

A tab holds the ID of the result its panel is for, not the item. `OnResultsChanged` redraws the panel when that ID is in the change, and selecting a row sets the ID. The rows expanded are kept by their path in the tree, from one item to the next.

An addon installed by strongbox for the first time gets a new ID. Its old row is gone, so nothing is selected, and the panel says so.

### Forms and Properties share the panel

The panel shows a form or Properties. Closing or submitting a form shows Properties again when it was open before, and hides the panel otherwise. The close button hides whichever is shown.

### Buttons are the enabled part of the context menu

They come from the same `SelectionGroups` call. Disabled services are left out, as an addon has 12 services and usually 7 or 8 are enabled. Buttons are laid out three to a row.

This gives the game track and strictness of an addons dir two buttons, instead of strongbox 7's dropdown and tick box. The alternative is a control in the panel for each setting, which would need a way for an item to say which of its values can be changed.

### One place opens links

`App.OpenLink` takes a URL and accepts only `https`, and `file` for a path that exists. For a file it opens the directory it is in, so a file from an addon is never run by the program for its type. It starts the desktop's opener directly, not through a shell: `xdg-open`, or its equivalent on Windows and macOS. What starts the opener, `App.OpenTarget`, can be replaced, and every test that opens a link replaces it. It is in the app and not the GUI because strongbox's "Browse" uses it too, so "Browse" works on Windows.

### Default values that depend on the selection

`ArgDef` gains `DefaultArgsFn`, given the form's other values, as `ArgChoice` already has `ChoiceArgsFn`.

### Web addresses of sources

`AddonSource` gains `WebURL(source_id)`, the opposite of `ParseURL`. A property test checks that `ParseURL(WebURL(id))` is `id`. `Addon` gets a derived field listing them. `SourceMap` does not, because it is written to nfo files.

## Risks / Trade-offs

- **Raw data is not friendly.** Names are internal and some data appears twice: an addon's primary directory is also in its list of directories.
- **Values that are not exported are missing**, such as whether an addons dir is selected. The table shows those.
- **Holding an arrow key** redraws the panel for each row. A selection overtaken by another before it is drawn is not drawn. Drawing an item with 105 releases takes 69 ms.
- **A narrow window** leaves less room for the table. The panel can be dragged narrower, and closed.
