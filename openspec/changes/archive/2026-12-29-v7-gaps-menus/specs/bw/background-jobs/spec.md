# Spec Delta

## MODIFIED Requirements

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
