# Proposal

## Why

The search tab only searches by text. It does not show where an addon comes from, when it was updated or whether it is starred, and installing needs the context menu. This is section 6 of `docs/v7-feature-gaps.md`.

## What Changes

- **Filters (3i, 4i, 5i).** Beside the search box: "starred only", a menu of addon hosts, and the tags chosen, with "any of" or "all of".
- **Tags are clicked to filter by them (11f)**, in the search tab and the installed tab. A click lists the addon's tags to choose from.
- **"Clear" (6i)** empties the search box and removes the filters.
- **An install column (1i)**, clicked to install that addon. It says "installed" for those that are, in place of the "installed" column. Their rows are dimmed (12i).
- **"Install selected" (1i)**, a button with the number of addons selected.
- **A star column (2i)**, clicked as in the installed tab.
- **Source and updated date are shown (7i)**, and the columns can be chosen and are kept, as in the installed tab.
- **Thousands separators in downloads (10i)**: 11,816.
- **"No addons found" (13i)** when nothing matches.
- **Fix: a search stays in force.** Today an addon that arrives or changes during a search is shown whether it matches or not, such as after switching catalogue.
- **Fix: starring an addon no longer marks every other addon as not installed.**
- **Fix: a date 28 or 29 days ago is "4 weeks ago"**, not "0 months ago". The updated date shows it often.

## Capabilities

### New Capabilities

- `bw/tab-filters`: narrowing a table by the values in its columns.

### Modified Capabilities

- `bw/tab-toolbar`: a button that acts on the selected rows, a message when nothing matches, and a search that replaces the filters.
- `strongbox/catalogue-search`: filters, columns and installing from the search tab.
- `strongbox/settings`: the search tab's columns and sorting.
- `strongbox/gui`: tags in the installed tab, and separators in numbers.

## Impact

- `bw/core`: `TabParts` gains filters and a message.
- `bw/ui`: the filters, buttons that follow the selection, and searching rows again as they change.
- `strongbox/main.go` and `strongbox/src`: `catalogue.go`, `match.go`, `provider.go`, `settings.go`, `addon.go`.
- `Result` and `ItemInfo` do not change. No new dependencies.

## Non-goals

- Paging and a random sample (8i, 9i), already decided against.
- A list of every tag. The short catalogue has 88, and a menu of them fills the screen.
- Keeping the search text or filters after a restart. Strongbox 7 does not.
- Progress bars in the search tab. Installing goes to the installed tab, as in strongbox 7.
- The changelog. It is updated once all the sections are done.
