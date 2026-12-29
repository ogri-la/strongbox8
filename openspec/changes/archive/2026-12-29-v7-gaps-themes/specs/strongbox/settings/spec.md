# Spec Delta

## MODIFIED Requirements

### Requirement: Supported preferences

The settings SHALL support these preferences, with these defaults when absent:

| preference | type | default | meaning |
|---|---|---|---|
| `selected-addon-dir` | path or empty | first available addons dir | the selected addons dir |
| `selected-catalogue` | catalogue name | first catalogue in the list | the catalogue to search and match against |
| `addon-zips-to-keep` | non-negative integer or null | null | downloaded zips to keep per addon; null keeps all |
| `keep-user-catalogue-updated` | boolean | false | refresh the user catalogue when older than 28 days |
| `check-for-update` | boolean | true | check for a newer strongbox release at startup |
| `ui-selected-columns` | list of column names | the default column list | columns shown in the installed tab, in order |
| `ui-sort-columns` | list of objects with a `column` name and `descending` true or false | empty | how the installed tab is sorted, the first column first |
| `ui-search-columns` | list of column names | the default search columns | columns shown in the search tab, in order |
| `ui-search-sort-columns` | list as `ui-sort-columns` | empty | how the search tab is sorted, the first column first |
| `selected-gui-theme` | `light` or `dark` | `light` | the GUI's theme. `dark-green` and `dark-orange`, from strongbox 7, are read as `dark` |

#### Scenario: Defaults

- **WHEN** settings contain no preferences
- **THEN** `addon-zips-to-keep` is null, `keep-user-catalogue-updated` is false and `check-for-update` is true

#### Scenario: Sort column not known

- **WHEN** `ui-sort-columns` has an entry for `name` and one for `bogus`
- **THEN** the installed tab is sorted by name, and a WARN names `bogus`

#### Scenario: Old default columns

- **WHEN** settings imported from strongbox 7 have its first default column list
- **THEN** the default column list is used

#### Scenario: Order in strongbox 7

- **WHEN** settings imported from strongbox 7 list the columns `uber-button`, `name` and `starred`
- **THEN** they are shown in strongbox 7's order: starred, name, status

#### Scenario: Old default columns chosen in strongbox 8

- **WHEN** the user chooses the same columns in strongbox 8 and restarts it
- **THEN** those columns are shown

#### Scenario: Search columns

- **WHEN** settings have no `ui-search-columns`
- **THEN** the search tab shows its default columns

#### Scenario: Theme from strongbox 7

- **WHEN** settings imported from strongbox 7 have the theme `dark-orange`
- **THEN** strongbox opens in the dark theme, and `dark` is saved

#### Scenario: Unknown theme

- **WHEN** settings have the theme `purple`
- **THEN** the light theme is used and a WARN names `purple`
