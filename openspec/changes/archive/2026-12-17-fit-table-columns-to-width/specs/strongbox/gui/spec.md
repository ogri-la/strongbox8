## ADDED Requirements

### Requirement: Tab column fitting

Each strongbox tab SHALL declare one stretch column, as defined by `bw/table-column-fitting`. All other declared columns SHALL be fit columns.

The stretch columns SHALL be:

| tab | stretch column | minimum width (characters) | maximum width after right-sizing (characters) |
|---|---|---|---|
| installed | description | 20 | 100 |
| search | description | 30 | 100 |
| files | name | 30 | none |

The fit columns SHALL have these maximum widths, on every tab that shows them. A fit column not listed SHALL have no maximum width.

| column | maximum width (characters) |
|---|---|
| name | 30 |
| tags | 20 |
| installed version | 25 |
| available version | 25 |
| combined version | 30 |

A width in characters is a multiple of the width of the digit `0` in the table's font. Most letters are narrower, so a name column 30 characters wide shows about 40 letters, which is the full name of about 99% of catalogue addons.

#### Scenario: Installed tab fills its width

- **WHEN** the installed tab shows addons and the window is wider than the shown columns need
- **THEN** the description column takes the blank space and no blank space remains after the last column

#### Scenario: Description hidden on the installed tab

- **WHEN** the `ui-selected-columns` preference does not include description
- **THEN** the last shown column takes the blank space

#### Scenario: Narrow window

- **WHEN** the installed tab is narrowed until the description column is at its minimum width
- **THEN** the name and version columns keep their widths and the description values are truncated
