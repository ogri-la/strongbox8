# bw/log Specification

## Purpose
Keeps what the application logged as a list the user can read, narrow to what they are looking at, and share.

## Requirements

### Requirement: Messages are recorded

Every message logged at INFO or above SHALL be recorded with its time, level, text and metadata. The metadata MAY have the ID of the result the message is about. A DEBUG message SHALL be recorded only when the verbosity is `debug` and it names a result. The newest 5,000 messages SHALL be kept. Recording SHALL NOT wait for the application's state or for the GUI. Results SHALL hold nothing from the log.

#### Scenario: About a result

- **WHEN** a WARN naming the result `a` is logged
- **THEN** the log's newest message has the item ID `a`, and the result `a` is unchanged

#### Scenario: Logged while state is changing

- **WHEN** a message is logged from inside a state update
- **THEN** it is recorded and the update completes

#### Scenario: Oldest removed

- **WHEN** 5,001 messages have been logged
- **THEN** the first is no longer recorded

### Requirement: Messages are counted by result

The log SHALL give the number of messages at each level about a result, and about everything. A message repeated with the same level, text and metadata SHALL be counted once. A provider SHALL be able to restart the counts for one result and those below it, or for everything. Messages from before a restart SHALL stay in the log and SHALL NOT be counted.

#### Scenario: Counted by level

- **WHEN** two different WARN and one ERROR about `a`, and one WARN about `b`, have been logged
- **THEN** `a` has two warnings and one error

#### Scenario: Repeated

- **WHEN** the same WARN about `a` is logged three times
- **THEN** `a` has one warning and the log has three messages

#### Scenario: Restarted

- **WHEN** `a` and `b` each have one warning and the counts for `a` are restarted
- **THEN** `a` has none, `b` has one, and both messages are still in the log

### Requirement: Rows show their counts

A tab SHALL be able to have a status column (see `bw/table-cells`) showing how many warnings and errors the log has about a row and the rows below it, such as `✖ 1 ⚠ 2`, and in words when pointed at. It SHALL change when a message is logged or counts are restarted, without the row's result changing, and SHALL be right after a result is replaced by another with the same ID.

#### Scenario: About a child

- **WHEN** a WARN about a result two levels below `a` is logged
- **THEN** the row for `a` shows `⚠ 1`

#### Scenario: Result replaced

- **WHEN** `a` has one warning and is replaced by a new result with the same ID
- **THEN** its row still shows `⚠ 1`

### Requirement: Log tab

The GUI SHALL have a log tab listing recorded messages, newest first, with columns for time, level, what the message is about, the message and its details. Warnings and errors SHALL each have their own text colour. The search box SHALL match any column. The user SHALL be able to show only WARN and above or only ERROR. Each choice SHALL show how many messages it has.

#### Scenario: New message

- **WHEN** the log tab is open and a message is logged
- **THEN** it appears at the top without the tab being reloaded

#### Scenario: Only errors

- **WHEN** one INFO, two WARN and one ERROR have been logged and the user chooses errors
- **THEN** one row is shown and the choices show 4, 3 and 1

### Requirement: Jump to a filtered log

Every row's context menu SHALL offer "Show log". It SHALL open the log tab showing only messages about the selected results and the results below them. The log tab SHALL say what it is limited to and offer to show everything again.

#### Scenario: From a row

- **WHEN** messages about `a`, about a child of `a` and about `b` have been logged, and the user chooses "Show log" on `a`
- **THEN** the log tab is shown with the first two messages and names `a`

#### Scenario: Show everything

- **WHEN** the log tab is limited to `a` and the user chooses to show everything
- **THEN** all three messages are shown

### Requirement: Count in the status bar

The status bar SHALL show how many warnings and errors the log counts about everything, and nothing when there are none. Clicking the count SHALL open the log tab showing WARN and above, or only ERROR when there is an error.

#### Scenario: Two warnings

- **WHEN** there are two warnings and no errors
- **THEN** the status bar shows `2 warnings`, and clicking it opens the log tab showing WARN and above

### Requirement: Shareable log file

When the application is asked for a log file it SHALL write every message, DEBUG included, except those about drawing the GUI, to a new file readable only by the user. The file SHALL begin with the application's name and version, the operating system, architecture, desktop session, packaging and Go version. The home directory SHALL be written as `~`, the user's name as `<user>` and the computer's name as `<host>`. Query strings SHALL be removed from URLs.

#### Scenario: Home directory

- **WHEN** the home directory is `/home/alice` and a message has the path `/home/alice/wow/AddOns`
- **THEN** the file has `~/wow/AddOns`

#### Scenario: User name elsewhere

- **WHEN** the user is `alice` and a message has the path `/run/media/alice/wow`
- **THEN** the file has `/run/media/<user>/wow`

#### Scenario: Signed URL

- **WHEN** a message has the URL `https://example.org/a.zip?sig=abc`
- **THEN** the file has `https://example.org/a.zip` and not `abc`

#### Scenario: Not asked for

- **WHEN** the application is started without asking for a log file
- **THEN** no log file or log directory is created
