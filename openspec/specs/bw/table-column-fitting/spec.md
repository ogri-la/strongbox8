# bw/table-column-fitting Specification

## Purpose

Defines how the columns of a GUI tab's table share the table's horizontal width, so the columns fill the table without blank space, values that matter stay readable, and prose columns give up width first.

## Requirements

### Requirement: Columns are fit or stretch columns

A provider SHALL be able to declare each column of a tab as a fit column or a stretch column. A column that is not declared, including a column created from the keys of an item, SHALL be a fit column.

A fit column SHALL be as wide as its widest visible value or its header, whichever is wider. When the declaration gives a maximum width, the fit column SHALL NOT be wider than that maximum. Automatic layout SHALL NOT make a fit column narrower than this width.

A stretch column SHALL declare a minimum width, in characters. A stretch column's width SHALL be its minimum width plus its share of any blank space. A value wider than its stretch column SHALL be truncated with an ellipsis.

#### Scenario: Fit column shows its widest value

- **WHEN** a fit column without a maximum width holds a value wider than its header
- **THEN** the column is wide enough to show the whole value

#### Scenario: Fit column with a maximum width

- **WHEN** a fit column with a maximum width of 15 characters holds a value of 40 characters
- **THEN** the column is 15 characters wide and the value is truncated

#### Scenario: Stretch column truncates a long value

- **WHEN** a stretch column holds a value wider than the column
- **THEN** the value is truncated with an ellipsis and the other columns keep their widths

#### Scenario: Undeclared column

- **WHEN** rows add a column that the tab did not declare
- **THEN** the column is a fit column

### Requirement: Declared visibility and order are applied

After a tab declares its columns, each declared column SHALL be hidden in the table when its declaration marks it hidden and shown when it does not, including on the tab's first declaration and when a hidden column is declared visible again. A column that exists in the table but is not in the declaration SHALL be hidden.

The declared columns SHALL be the table's first columns, in declared order. A row's expand control, and the text of the placeholder row shown while a row's children load, SHALL be in the first visible column.

#### Scenario: Hidden on the first declaration

- **WHEN** a tab's first declaration marks a column hidden
- **THEN** the column is not shown in the table

#### Scenario: Hidden column declared visible again

- **WHEN** a column hidden by one declaration is not marked hidden by the next
- **THEN** the column is shown in the table

#### Scenario: Columns declared in a new order

- **WHEN** a tab declares its columns in a different order from its previous declaration
- **THEN** the table shows the columns in the new order

#### Scenario: First column hidden

- **WHEN** a tab's first declared column is hidden
- **THEN** the expand controls are in the first visible column

#### Scenario: Placeholder row when the first visible column changes

- **WHEN** a row shows a placeholder row and the tab's next declaration hides the column that holds its text
- **THEN** the placeholder row's text moves to the new first visible column

### Requirement: Stretch columns fill the table

When the visible columns are together narrower than the table, the visible stretch columns SHALL take the blank space, in proportion to their widths, so that no blank space remains to the right of the last column. This SHALL hold after the table is resized, including when the details pane opens or closes, and after columns are shown, hidden or moved.

#### Scenario: Wide table

- **WHEN** a tab with one visible stretch column is wider than the widths its columns need
- **THEN** the right edge of the last visible column meets the right edge of the table

#### Scenario: Details pane closes

- **WHEN** the details pane closes and the table becomes wider
- **THEN** the stretch columns become wider and no blank space remains

#### Scenario: Two stretch columns

- **WHEN** a tab has two visible stretch columns, one twice as wide as the other, and the table has blank space
- **THEN** the wider column takes about two thirds of the blank space and the narrower column takes about one third

### Requirement: Stretch columns give up width before the table scrolls

When the table becomes narrower, the stretch columns SHALL become narrower, down to their minimum widths, before any fit column becomes narrower. A stretch column the user has resized or right-sized SHALL use its new base width in place of its minimum width, see "Columns fill the table after interactive resizing". When the table is narrower than the fit columns' widths plus the stretch columns' minimum widths, the columns SHALL keep those widths and the table SHALL scroll horizontally.

#### Scenario: Table narrows

- **WHEN** the table becomes narrower and the stretch columns are wider than their minimum widths
- **THEN** the stretch columns become narrower and every fit column keeps its width

#### Scenario: Table narrower than the minimum

- **WHEN** the table is narrower than the fit columns' widths plus the stretch columns' minimum widths
- **THEN** each stretch column is at its minimum width, each fit column keeps its width, and the table scrolls horizontally

### Requirement: Last visible column stretches when no stretch column is visible

When none of a tab's stretch columns is visible, the last visible column SHALL stretch, so that no blank space remains. This SHALL apply when the tab declares its columns, and when rows add columns to a tab that declares none. The last visible column SHALL keep its declared widths and take the blank space. When a declared stretch column becomes visible again, only the declared stretch columns SHALL stretch.

#### Scenario: Stretch column hidden

- **WHEN** a tab's only stretch column is hidden by a new column declaration
- **THEN** the last visible column takes the blank space

#### Scenario: Stretch column shown again

- **WHEN** a hidden stretch column becomes visible by a new column declaration
- **THEN** the stretch column takes the blank space and the column that took it as a fallback returns to its own width

#### Scenario: Rows after an empty declaration

- **WHEN** a tab declares no columns, which hides its columns, and rows are then added
- **THEN** the rows' columns are shown and the last column takes the blank space

#### Scenario: Tab that declares no columns

- **WHEN** rows add columns to a tab that declares no columns
- **THEN** each column is a fit column and the last column takes the blank space

### Requirement: Columns fill the table after interactive resizing

When the user resizes or right-sizes a column, the stretch columns SHALL take or give back the difference, so that the columns still fill the table.

A fit column dragged to a new width SHALL keep that width, narrower or wider than its values.

A stretch column dragged to a new width SHALL use a new base width in place of its minimum width, including a base narrower than the minimum width. While another visible stretch column can take the difference, the dragged column SHALL show the chosen width. When the dragged column is the only visible stretch column and is dragged narrower than the table allows, it SHALL take the blank space again at once, and its new base SHALL apply when the table narrows.

Right-sizing a column SHALL make it as wide as its widest visible value or header, capped by its maximum width when it has one. A right-sized stretch column SHALL still take a share of the blank space, and that right-sized width SHALL be its new base when the table narrows.

#### Scenario: User narrows a fit column

- **WHEN** the user drags a fit column narrower
- **THEN** the stretch columns become wider by the same amount and no blank space remains

#### Scenario: User right-sizes a column

- **WHEN** the user right-sizes a fit column that was wider than its values
- **THEN** the column becomes as wide as its widest value or header and the stretch columns take the space it gave up

#### Scenario: User right-sizes a stretch column

- **WHEN** the user right-sizes a stretch column with a maximum width
- **THEN** the column becomes as wide as its widest value, capped by its maximum width, and the pointer returns to its normal cursor
- **AND** when the table later narrows, the column becomes no narrower than that width before the table scrolls

#### Scenario: User resizes one of two stretch columns

- **WHEN** a tab has two visible stretch columns and the user drags one of them to a narrower width
- **THEN** the dragged column shows the chosen width, the other stretch column takes the difference, and no blank space remains

#### Scenario: User narrows the only stretch column

- **WHEN** a tab has one visible stretch column and the user drags it narrower
- **THEN** the column takes the blank space again, so no blank space remains
- **AND** when the table later narrows, the column becomes as narrow as the dragged width before the table scrolls

### Requirement: Column declarations are validated

A column declaration that the table cannot honour SHALL be rejected as a programming error when the tab's columns are declared. These declarations SHALL be rejected:

| declaration | reason |
|---|---|
| a stretch column without a minimum width | its resting width would be its widest value, so it would not give up width |
| a minimum width on a fit column | a fit column's width follows its values |
| a negative minimum or maximum width | widths are in characters |
| a minimum width greater than the maximum width | the column cannot satisfy both |
| a column without a title | a column is found by its title |
| two columns with the same title | a column is found by its title |

#### Scenario: Stretch column without a minimum width

- **WHEN** a tab declares a stretch column with no minimum width
- **THEN** the declaration is rejected and no column is changed

#### Scenario: Minimum width on a fit column

- **WHEN** a tab declares a fit column with a minimum width
- **THEN** the declaration is rejected and no column is changed

### Requirement: Column widths apply when a column is first declared

A column's kind and widths SHALL apply when the tab first declares the column, whether the declaration creates the column or rows created it before. A later declaration of the same tab SHALL update which columns stretch, but SHALL NOT reset the widths of columns it declared before, so widths the user chose are kept.

#### Scenario: Column created by rows before its declaration

- **WHEN** rows create a column and the tab then declares it a stretch column
- **THEN** the column rests at its minimum width

#### Scenario: Redeclaring columns keeps a user's width

- **WHEN** the user drags a column to a new width and the tab then declares its columns again
- **THEN** the column keeps the width the user chose
