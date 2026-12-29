# Proposal

## Why

"Properties" is in every row's context menu and does nothing. Strongbox 7 showed an addon's details in a tab of its own. Here they are shown in the side panel, by the application, in the same way for every type of item. This is section 4 of `docs/v7-feature-gaps.md`.

## What Changes

- **Properties shows an item's raw data** as names and values in the side panel (1g, 6g). Values holding other values can be expanded. It is the item as it is held in memory, turned into JSON, so it needs nothing from a provider and works for every type: an addons dir, an addon, one of its directories, a `.toc` file, a catalogue addon, a file or a log message.
- **What strongbox 7 showed in separate lists is in the raw data**: an addon's releases, its directories (4g), and every addon that owns a shared directory (5g).
- **Buttons for the item's actions** (2g, 3g, 3f): those its context menu has enabled, plus "Show log". An addon has "Releases", an addons dir has "Set game track" and "Set strictness".
- **Links.** A value that is a web address or the path of a local file opens when it is clicked (6f, 10f). An addon also lists the web page of each source it is available from (7f).
- **"Copy as JSON"** copies the item's data, for a bug report.
- **The panel follows the selected row** while it is open, and changes when the item does.
- **"Set game track" and "Set strictness" start at the current value.** "Set strictness" always starts ticked today.

## Capabilities

### New Capabilities

- `bw/properties`: showing any item's raw data, its actions and its links.

### Modified Capabilities

- `strongbox/gui`: the web pages of an addon's sources.
- `strongbox/addons-dir-management`: the forms start at the current value.

## Impact

- `bw/core`: turning an item into names and values, and a default value for a form field that depends on the selection.
- `bw/ui`: the panel, shared with forms, and one place that opens links.
- `strongbox/src`: a web address for each source, the two forms, and "Browse" uses the same opener.
- `Result` and `ItemInfo` do not change. No new dependencies.

## Non-goals

- Changing a value by editing it in the panel.
- A tab per addon, and a list of open tabs (5b, 8g).
- Opening Properties with a double click (17f). A double click expands a row, as today.
- An install button for each release (3g). "Releases" offers the same list in a form.
- Listing the item's log messages in the panel (7g). "Show log" does that.
- The changelog. It is updated once all the sections are done.
