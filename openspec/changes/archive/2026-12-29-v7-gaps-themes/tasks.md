# Tasks

Write each test first and see it fail.

## 1. Themes (boardwalk)

- [x] 1.1 Add the tables of colours. Verify: unit tests that both have every name asked for, that each is a colour, and of the contrast of every pair.
- [x] 1.2 Take every colour in Go and Tcl from the theme. Verify: a test that no other file has a colour in it, and that the light theme's screenshot is as before but for colours changed for contrast.
- [x] 1.3 Add the dark Tk theme. Verify: GUI test of each kind of widget.
- [x] 1.4 Change theme while running. Verify: GUI tests of tagged rows, the selection, Properties, a progress bar, "About", a menu, a tooltip and an empty table's message, both ways, and a benchmark with 6,139 rows, recorded here. Result (`Benchmark_theme`): 0.5 s either way.
- [x] 1.5 Add the "View" items, the theme to start with and the call on a change. Verify: GUI tests of the ticks, a change, and an unknown name.

## 2. Strongbox

- [x] 2.1 Read and save `light` and `dark`, and carry over the others. Verify: tests of each name, in a file from each strongbox.
- [x] 2.2 Read the theme before the GUI starts, and keep changes. Verify: tests with no file, a strongbox 7 file, a strongbox 8 file and one that cannot be read, and a workflow test that changes it and reads the file.

## 3. Finish

- [x] 3.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items. Verify: read the diff.
- [x] 3.2 Run what `./manage.sh test` runs, `./manage.sh lint` and `openspec validate v7-gaps-themes --strict`. Verify: all exit 0.
- [x] 3.3 Run the built app under Xvfb with `XDG_CONFIG_HOME` and `XDG_DATA_HOME` set to a throwaway profile: each tab, a form, Properties and "About" in both themes, a change, and a restart in dark. Verify: screenshots, and frames of the start that show no light window.
