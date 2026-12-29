# bw/background-jobs Specification

## Purpose

Lets providers run long work in the background while boardwalk shows the user what is happening, which rows are affected, and when it is done.

## Requirements

### Requirement: Tracked jobs

A provider SHALL be able to start a named background job, optionally with a known number of steps, report progress, and finish it. A job MAY be about one result. Boardwalk SHALL track running jobs in application state.

#### Scenario: Job lifecycle

- **WHEN** a job named "checking for updates" with 10 steps reports 4 steps done
- **THEN** application state shows that job running at 4 of 10

#### Scenario: About a result

- **WHEN** a job about the result `a` is started
- **THEN** application state shows it running with the ID `a`, and the result `a` is unchanged

### Requirement: Status bar

The GUI SHALL show a status bar. While jobs run, it SHALL show the name and progress of each running job that is not about one result. When none run, it SHALL show the text providers give for the application's state, or that the application is idle when they give none. Clicking that text SHALL call the service the provider names, if it names one. When a newer version of the application is known, the status bar SHALL say so, and clicking that SHALL open its web page.

#### Scenario: Idle

- **WHEN** no jobs are running
- **THEN** the status bar shows the application is idle

#### Scenario: Running

- **WHEN** a job "checking for updates" is at 4 of 10
- **THEN** the status bar shows "checking for updates" with 4 of 10

#### Scenario: Job about a result

- **WHEN** "downloading" is at 3 of 10 and seven jobs about results are running
- **THEN** the status bar shows only "downloading" with 3 of 10

#### Scenario: Provider's text

- **WHEN** no jobs are running, a provider's text is `3 addons` and an addon is then added
- **THEN** the status bar shows `3 addons`, then `4 addons`

#### Scenario: Newer version

- **WHEN** version 8.1.0 is known to be available
- **THEN** the status bar shows that it is, and clicking it opens the releases page

### Requirement: Busy rows

A provider SHALL be able to mark a result busy and clear the mark. A busy result's row SHALL be visibly distinct and SHALL return to normal when the mark is cleared.

#### Scenario: Busy then done

- **WHEN** a result is marked busy and then cleared
- **THEN** its row is shown busy and then normal

### Requirement: Waiting for idle

Boardwalk SHALL provide a way to wait until every running service, background job and pending state update has finished, so tests can make assertions deterministically.

#### Scenario: Test waits

- **WHEN** a test starts a service that starts a background job and then waits for idle
- **THEN** the wait returns only after the job has finished and its state updates are applied
