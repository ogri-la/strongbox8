# Tasks

Write each test first and see it fail.

## 1. Menus (boardwalk)

- [x] 1.1 Add ticks and arguments to menu items. Verify: GUI tests of each, a disabled item beside a tick, and a service that still needs a form.
- [x] 1.2 Underline a letter for each menu. Verify: unit tests of the same first letter and of a name with none left, and a GUI test with Alt.
- [x] 1.3 Bind keys. Verify: unit tests of the names, valid and not, and GUI tests with real keys: from a table, in a text box, disabled, a key used twice, and Esc with Properties and with a form.
- [x] 1.4 List the tabs in "View". Verify: GUI test.
- [x] 1.5 Replace the About dialog. Verify: GUI tests of the lines, a link clicked, and closing it.

## 2. Status bar and Properties (boardwalk)

- [x] 2.1 Show the providers' text when no job is running. Verify: GUI tests as the state and jobs change, two providers, none, and a click.
- [x] 2.2 Show a newer version. Verify: GUI test of the text and the link opened.
- [x] 2.3 Add the action that opens Properties. Verify: GUI test with a result no tab lists.

## 3. Strongbox

- [x] 3.1 Browse and remove the selected addons dir from "File". Verify: workflow tests, and with no addons dir.
- [x] 3.2 List the catalogues. Verify: workflow test that switches and reads the ticks.
- [x] 3.3 Turn preferences on and off, and edit the number of zips. Verify: workflow test that reads the settings file.
- [x] 3.4 Count addons. Verify: unit tests with and without a catalogue and an addons dir, and a benchmark with 12,278 addons, recorded here. Result (`Benchmark_current_stats`): 0.24 ms.
- [x] 3.5 Statistics. Verify: unit tests of the counts, of GitHub's answer, a failure, and that the token is not in it.
- [x] 3.6 Declare F5. Verify: workflow test that pressing it refreshes.

## 4. Finish

- [x] 4.1 Record this section's decisions in `docs/v7-feature-gaps.md` and mark its items. Verify: read the diff.
- [x] 4.2 Run `./manage.sh test`, `./manage.sh lint` and `openspec validate v7-gaps-menus --strict`. Verify: all exit 0.
- [x] 4.3 Run the built app under Xvfb with `XDG_CONFIG_HOME` and `XDG_DATA_HOME` set to a throwaway profile: each menu, each key, the statistics and a restart. Verify: screenshots.
