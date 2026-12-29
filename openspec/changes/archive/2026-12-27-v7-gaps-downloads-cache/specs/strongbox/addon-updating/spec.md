# Spec Delta

## ADDED Requirements

### Requirement: Downloads run together and installs run in order

Updating or re-installing several addons SHALL download them several at a time, then install them one at a time, ordered by name and then by group ID, whatever order the downloads finish in. Each addon SHALL be read again just before it is installed. One that is gone, or can no longer be updated or re-installed, SHALL be skipped and its downloaded zip deleted. The release installed SHALL be the one that was downloaded.

#### Scenario: Order

- **WHEN** Charlie, Alpha and Bravo are updated and Bravo's download finishes first
- **THEN** they are installed in the order Alpha, Bravo, Charlie

#### Scenario: One download fails

- **WHEN** three addons are updated and the second's download fails
- **THEN** the first and third are installed and the failure is reported

#### Scenario: Replaced by an earlier install

- **WHEN** installing Alpha uninstalls Bravo, which was also being updated
- **THEN** Bravo is not installed again and its downloaded zip is deleted

#### Scenario: Two addons with the same name

- **WHEN** two addons named EveryAddon from different hosts are updated together
- **THEN** each is installed from its own download

#### Scenario: Rows

- **WHEN** three addons are being updated and the first has been installed
- **THEN** the other two rows are still shown busy

## MODIFIED Requirements

### Requirement: Update all

The user SHALL be able to update every updateable addon in the selected addons dir. While an update all is running, starting another SHALL be refused with a message that updates are in progress. A failure for one addon SHALL be reported and SHALL NOT stop the others.

#### Scenario: Update all

- **WHEN** three addons are updateable and the user chooses update all
- **THEN** all three are updated

#### Scenario: Already running

- **WHEN** the user chooses update all while an update all is running
- **THEN** no second update all starts and the user is told updates are in progress
