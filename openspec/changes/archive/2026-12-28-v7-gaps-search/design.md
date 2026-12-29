# Design

## Context

- A tab has one search function, given the search text and a row's cells. It runs off the Tk thread, and only rows whose visibility changes are touched. With 6,139 rows a search takes about 70 ms.
- Nothing searches again when rows are added or changed. Tried on 2026-12-28: three rows that did not match arrived during a search and were shown.
- Section 5 added clickable cells, provider-declared buttons, a message over an empty table, and columns the user chooses. All are used here.
- Of the 6,139 addons in the short catalogue, the 4,387 from GitHub have next to no tags. Tags come from WoWInterface.
- Strongbox 7 has no list of tags. A tag is a button on each addon that has it.

## Goals / Non-Goals

**Goals:**

- Filters that boardwalk works out from what is in the table, so another provider only has to name its columns.

**Non-Goals:**

- Filters over what is not in a column.

## Decisions

### A filter is a column and the values wanted in it

```
TabFilter { Column, Label string; Only string; Separator string }
```

| | control | a row matches when |
|---|---|---|
| `Only` is set | a tick box, "starred only" | its cell is `Only`, such as `★` |
| `Separator` is set | a button for each value chosen, and "any of" or "all of" | its cell, split by the separator, has any or all of them |
| neither | a menu of the values in the column, each with a tick | its cell is one of those ticked |

The state is a map from a column to the set of values wanted. An empty set matches every row. A row is shown when it matches the search text and every filter.

A provider declares these in `TabParts`, beside its buttons. The search function does not change. Boardwalk checks the filters first, on the same snapshot of cells and off the Tk thread.

The values of a menu are read from the table when it opens, so hosts follow the catalogue. A value that is ticked stays in the menu if no row has it any more.

Alternative: strongbox does its own filtering, given the state. It could filter by anything, but each provider would write the same code.

### Choosing a tag

A cell of a column with a separator, when clicked, opens a small menu of its values. Choosing one adds it to the filter. In the installed tab, which has no tag filter, the column names the tab to filter: it is brought to the front with that tag as its only filter. A chosen tag is a button beside the search box, and clicking it removes it.

This is one click more than strongbox 7, which had a button for each tag in every row. Thousands of rows of buttons are slow in Tk.

### Searching again

After rows are added or changed, the search and filters are applied to those rows. It is done with the sort after a change, before it. Unstarring an addon with "starred only" on therefore removes its row at once.

"Find similar", and a tag clicked in the installed tab, clear the filters first. An old filter could otherwise hide everything they look for.

### The install column

Its text is "install", "installed" when the addon is in the selected addons dir, or blank when there is no addons dir. Clicking it, and "Install selected", call the "Install" of the context menu. A service gains an optional `AppliesTo(Result)`, which says which rows a button or a clicked cell acts on: here, addons that are not installed. The context menu does not use it, so it still installs an installed addon again.

The column is beside the star. At the end it was off the right edge of a window of the default size.

An installed addon's row has the tag `TAG_MUTED`, as ignored addons do in the installed tab.

Starring an addon rebuilds the catalogue in state, and every addon was then shown as not installed until the next match. The addons are now marked as the catalogue is rebuilt.

### Buttons for the selection

A button whose service accepts a type of item acts on the selected rows of that type, and its label has their number: "Install selected (3)". It is updated when the selection changes. A button whose service accepts nothing is as before.

### Columns of the search tab

Declared and saved as in the installed tab. `ui-search-columns` and `ui-search-sort-columns` are new and optional, so the settings version stays 1. There is one preset, "Default": starred, install, source, name, description, tags, updated date and downloads.

### Numbers

Downloads are shown with a comma between thousands. Strongbox 7 used the separator of the computer's language. Go has no such thing built in, and the rest of strongbox is in English.

## Risks / Trade-offs

- **Filtering by a tag hides nearly every GitHub addon**, as they have none. Strongbox 7 does the same.
- **The search bar gets wider.** On a narrow window the chosen tags can be cut short. They wrap to a second line only if that proves simple.
- **Starring in the search tab rebuilds the catalogue in state.** Measured with 12,278 addons: 0.2 s, and 0.3 s with "starred only" on.
