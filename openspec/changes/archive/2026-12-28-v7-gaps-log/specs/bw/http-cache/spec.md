# Spec Delta

## MODIFIED Requirements

### Requirement: Failed requests are repeated

A request SHALL be attempted up to three times when its connection fails, breaks or times out before a response arrives, or its response is HTTP 500, 502, 503 or 504. Attempts SHALL be one second, then two seconds, apart. A repeat SHALL be logged at INFO: it is only a problem when every attempt fails. A host name that cannot be looked up, a network or host that cannot be reached, a refused destination, and any other response SHALL NOT be repeated.

#### Scenario: Second attempt succeeds

- **WHEN** a host responds with 503 and then with 200
- **THEN** the caller receives the 200

#### Scenario: Every attempt fails

- **WHEN** a host responds with 500 every time
- **THEN** three requests are made and the caller receives the 500

#### Scenario: Not found

- **WHEN** a host responds with 404
- **THEN** one request is made

#### Scenario: No network

- **WHEN** the host's name cannot be looked up
- **THEN** the request fails after one attempt
