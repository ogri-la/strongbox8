# Design

## Context

- The light theme, `parade`, is a Tk theme with colours and 80 small images for buttons, ticks and scrollbars. Tables, menus and tooltips are not part of Tk's themes and have colours of their own, fixed in Tcl. The colours of tagged rows and links are fixed in Go.
- `selected-gui-theme` is read and saved, and does nothing.
- The window is shown before the settings are loaded, as the provider loads them.
- Tried on 2026-12-28 in a window with 6,139 rows, a side panel and filters. A dark theme made only of colours, drawn by Tk's `clam`, looked right. Changing to it took 0.14 s, and back 0.7 s. What did not look right were the tagged rows, the progress bar and the lines between columns, which kept their light colours.

## Goals / Non-Goals

**Goals:**

- Each colour is in one place, for both themes.

**Non-Goals:**

- Images for the dark theme.

## Decisions

### A theme is a table of colours

```
Theme { Name string; TkTheme string; Colours map[string]string }   // "row-busy" => "#8be9fd"
```

There are two, in Go: `light` and `dark`. The dark one is the palette of Dracula, which is MIT licensed, used for what its specification says each colour is for: its selection, floating elements, comment for what is muted, cyan for links and purple for what has the keyboard. One colour is not its own: the background of a row with an update is half way between its background and its comment, so that a busy row on it can be read. Everything that has a colour asks the current theme for it by name: rows, links, tables, menus, tooltips and "About". The dark Tk theme is given its colours from the same table. Light's are those in use today, and its Tk theme stays as it is, images and all.

Alternative: recolour the images for the dark theme. Tk draws the same parts from colours alone, and 80 more images would have to be kept.

### Changing theme

Setting the theme tells Tk to use it, then colours what Tk's themes do not reach: each table, each menu, the open "About" window, and each row with a tag. Rows without one take their table's colours. A test lists every colour name that is asked for and checks that both themes have it, and another that no colour is written anywhere else.

Tk shades the edges of headings and lines from their colour, half way to white for a dark one. They are drawn flat in the dark theme. The lines between columns are plain frames that tablelist makes again as the columns change, so they are styled each time it does.

### Who keeps the choice

As with the layout of a table: the provider gives the GUI the theme to start with, and is told when the user changes it. Strongbox saves it in `selected-gui-theme`. "View" gets an item for each theme from boardwalk.

### Opening in the right theme

Strongbox reads the theme from the settings file before the GUI starts, by the same code that loads the settings, without keeping anything else from it. The first start after strongbox 7 reads strongbox 7's file. A file that cannot be read gives the light theme, and is reported when the settings are loaded.

### Names in the settings

`dark-green` and `dark-orange` become `dark` when the settings are read, in either strongbox's file. An unknown name becomes `light`, with a WARN.

### Can it be read

Each pair of text and background in a theme has a contrast of at least 4.5 to 1, the level WCAG 2 asks for text. Text for what is ignored or disabled is at least 3 to 1. A test works these out from the tables. Two of the light theme's fell short, for greyed out text and for muted rows, and are darker. Dracula's comment is 3.03 to 1 on its background and less on anything lighter, so it is only used on that and on what is darker.

## Risks / Trade-offs

- **Buttons and scrollbars have flatter shapes in dark**, as they have no images.
- **Changing takes 0.5 s with a full catalogue.** It is done rarely.
- **Windows draws the menu bar itself**, so it stays light there. To be seen on Windows.
