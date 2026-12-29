# Spec Delta

## MODIFIED Requirements

### Requirement: Tracked jobs

A provider SHALL be able to start a named background job, optionally with a known number of steps, report progress, and finish it. A job MAY be about one result. Boardwalk SHALL track running jobs in application state.

#### Scenario: Job lifecycle

- **WHEN** a job named "checking for updates" with 10 steps reports 4 steps done
- **THEN** application state shows that job running at 4 of 10

#### Scenario: About a result

- **WHEN** a job about the result `a` is started
- **THEN** application state shows it running with the ID `a`, and the result `a` is unchanged

### Requirement: Status bar

The GUI SHALL show a status bar. While jobs run, it SHALL show the name and progress of each running job that is not about one result. When none run, it SHALL show that the application is idle.

#### Scenario: Idle

- **WHEN** no jobs are running
- **THEN** the status bar shows the application is idle

#### Scenario: Running

- **WHEN** a job "checking for updates" is at 4 of 10
- **THEN** the status bar shows "checking for updates" with 4 of 10

#### Scenario: Job about a result

- **WHEN** "downloading" is at 3 of 10 and seven jobs about results are running
- **THEN** the status bar shows only "downloading" with 3 of 10
