# Proposal

## Why

Strongbox 7 has a light theme and three dark ones. Strongbox 8 is always light, and keeps the user's choice without using it. This is section 8, the last, of `docs/v7-feature-gaps.md`.

## What Changes

- **A dark theme (3b)**, beside the light one. Its colours are those of [Dracula](https://github.com/dracula/dracula-theme), which strongbox 7's dark theme followed too.
- **"View" has "Light theme" and "Dark theme"**, the one in use ticked. Choosing one changes it at once, and it is kept.
- **A user's theme is carried over.** Strongbox 7's light stays light. Its dark, dark-green and dark-orange become dark.
- **Strongbox opens in the chosen theme**, without showing the other first.

## Capabilities

### New Capabilities

- `bw/themes`: the themes, changing between them, and that what they show can be read.

### Modified Capabilities

- `strongbox/gui`: the "View" menu.
- `strongbox/settings`: `selected-gui-theme` is used, and is `light` or `dark`.

## Impact

- `bw/ui`: the colours of rows, links, tables, menus, tooltips and "About" come from the theme.
- `bw/ui/tcl-tk`: a dark theme.
- `strongbox/main.go` and `strongbox/src/settings.go`.
- No new dependencies. The light theme looks as it does now, but for greyed out text, which is darker.

## Non-goals

- Strongbox 7's green and orange accents.
- Following the desktop's light or dark setting. There is no one way to ask on Linux and Windows.
- Themes made by users.
- Changing the light theme.
