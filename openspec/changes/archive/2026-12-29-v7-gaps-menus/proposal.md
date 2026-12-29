# Proposal

## Why

Strongbox 8 has no keyboard shortcuts, its catalogue and preferences are behind forms, and its status bar says "idle". This is section 7 of `docs/v7-feature-gaps.md`.

## What Changes

- **Few keyboard shortcuts (1d, 2d, 3d)**: F5 refreshes, Ctrl+Q quits and Esc closes the side panel. Ctrl+F already goes to the search box. Strongbox 7's others are left out.
- **Alt opens a menu (4d)** by its underlined letter.
- **The "View" menu lists the tabs (4b).**
- **"Browse addons directory" and "Remove addons directory" in "File" (5a)**, for the selected one.
- **The "Catalogue" menu lists the catalogues (1e)**, the current one ticked. Choosing one switches to it.
- **The "Preferences" menu has ticks (2e)** for keeping the user catalogue updated and checking for a newer strongbox. "Addon zips to keep" opens a form with a number.
- **Links in "About" are clicked (3e).**
- **Fix: an item of "Provider Services" no longer stops the application.**
- **The status bar counts addons (4h)** when nothing is running: "6,139 addons in catalogue, 23 installed addons, 5 matched, 2 addon dirs".
- **Statistics (3h)**, by clicking that text or from "View": addons for each host, starred, ignored, the size of what is installed, and GitHub's request limit.
- **A newer strongbox is announced in the status bar (4f).** Clicking it opens the releases page.

## Capabilities

### New Capabilities

- `bw/menus`: menu items with shortcuts and ticks, and the About window.

### Modified Capabilities

- `bw/background-jobs`: what the status bar shows when nothing is running, and a newer version.
- `bw/properties`: a provider can open Properties for a result.
- `strongbox/gui`: the menus, shortcuts, status text and statistics.
- `strongbox/self-update-check`: a newer strongbox is shown in the status bar.

## Impact

- `bw/core`: `MenuItem` gains a key, a tick and arguments. The `Provider` interface gains the status text. An action that opens Properties.
- `bw/ui`: ticks, shortcuts, the About window and the status bar.
- `strongbox/src`: `provider.go`, and a new `stats.go`.
- "Preferences > Preferences" and "Catalogue > Switch catalogue" are replaced. No new dependencies.

## Non-goals

- The user changing the shortcuts.
- A theme in the "View" menu. That is section 8.
- Strongbox 7's Ctrl+N, B, U, I, H, L and W. A menu, a tab or a button does each of them.
- The changelog. It is updated once all the sections are done.
