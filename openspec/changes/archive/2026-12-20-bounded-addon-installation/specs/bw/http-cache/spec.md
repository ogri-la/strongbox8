## ADDED Requirements

### Requirement: Responses and downloads are bounded

A request for a response body and a file download SHALL each take a maximum size from the caller. A maximum of zero or less SHALL be refused without a request. A response to a request made without a maximum SHALL NOT be cached. A cached response SHALL be read within the maximum of the request it answers. The size SHALL be counted from the bytes received, not from `Content-Length`. A response over the maximum SHALL fail with an error naming the URL and the maximum. A file download over the maximum SHALL leave no destination or temporary file. A response over the maximum SHALL NOT be cached. A `Content-Length` larger than the maximum SHALL fail the request before the body is read.

#### Scenario: Body over the maximum

- **WHEN** a response body is 2 MiB and its maximum is 1 MiB
- **THEN** the request fails and nothing is cached

#### Scenario: Lying Content-Length

- **WHEN** a response declares `Content-Length: 100` and sends 2 MiB, with a maximum of 1 MiB
- **THEN** the request fails once 1 MiB has been received

#### Scenario: Cached under a larger maximum

- **WHEN** a 2 KiB response is cached, and the same URL is requested with a maximum of 1 KiB
- **THEN** the request fails

#### Scenario: File download over the maximum

- **WHEN** a file download sends more than its maximum
- **THEN** no destination file and no temporary file exist afterwards
