# bw/http-cache Specification

## Purpose

Makes boardwalk's HTTP layer cache responses for a bounded time, store them where the application keeps its data, download files atomically, and be fully replaceable in tests.

## Requirements

### Requirement: Cache expiry

A cached HTTP response SHALL be used without asking its host only when it is younger than its expiry, one hour by default. For an older entry the host SHALL be asked again. Error responses and non-2xx responses SHALL NOT be cached. Entries neither stored nor confirmed by their host in the last 30 days SHALL be deleted when the application starts. The application SHALL be able to expire every entry at once without deleting any.

#### Scenario: Fresh entry

- **WHEN** a URL was fetched 10 minutes ago and is requested again
- **THEN** no network request is made

#### Scenario: Expired entry

- **WHEN** a URL was fetched 2 hours ago and is requested again
- **THEN** a network request is made and, when the response has changed, the cache entry is replaced

#### Scenario: Everything expired

- **WHEN** a URL was fetched 10 minutes ago, the application expires every entry, and the URL is requested twice
- **THEN** one network request is made

### Requirement: Cache location

The HTTP cache SHALL be stored in a `cache` directory inside the application's data directory, not in a shared system directory. The cache directory SHALL be readable only by the user (mode `0o700`), and cache files SHALL be readable and writeable only by the user (mode `0o600`).

#### Scenario: Location

- **WHEN** the application's data directory is `/tmp/data/app`
- **THEN** cache entries are written under `/tmp/data/app/cache`

#### Scenario: Private cache

- **WHEN** a response is cached
- **THEN** the cache directory's mode is `0o700` and the cache file's mode is `0o600`

#### Scenario: Existing cache directory

- **WHEN** the cache directory exists with mode `0o755`
- **THEN** its mode is changed to `0o700` when the application starts

### Requirement: Atomic file downloads

Downloading a file SHALL write to a temporary file in the destination directory and rename it into place only after a successful, complete response. A non-2xx response other than the 304 of an unchanged file, or an interrupted transfer, SHALL leave any existing destination file unchanged, SHALL NOT create the destination file, and SHALL remove the temporary file.

#### Scenario: Not found

- **WHEN** a download responds with HTTP 404
- **THEN** no destination file exists afterwards

#### Scenario: Existing file preserved

- **WHEN** a download of an existing file fails part way
- **THEN** the existing file is unchanged

### Requirement: Requests identify the application

HTTP requests SHALL send a User-Agent naming the application, its version and its project URL, and SHALL time out when a host does not respond within a bounded time.

#### Scenario: User agent

- **WHEN** any request is made
- **THEN** it carries the application's User-Agent

### Requirement: Isolated fake transport for tests

Tests SHALL be able to replace all HTTP access, including file downloads, with fixtures keyed by URL. In isolation mode, a request for a URL with no fixture SHALL fail the request and be recorded so the test can fail.

#### Scenario: Unrouted request

- **WHEN** a test in isolation mode triggers a request for a URL with no fixture
- **THEN** the request fails and the test can see which URL was requested

### Requirement: Responses and downloads are bounded

A request for a response body and a file download SHALL each take a maximum size from the caller. A maximum of zero or less SHALL be refused without a request. A response to a request made without a maximum SHALL NOT be cached. A cached response SHALL be read within the maximum of the request it answers. The size SHALL be counted from the bytes received, not from `Content-Length`. A response over the maximum SHALL fail with an error naming the URL and the maximum. A file download over the maximum SHALL leave no destination or temporary file. A response over the maximum SHALL NOT be cached. A `Content-Length` larger than the maximum SHALL fail the request before the body is read.

#### Scenario: Body over the maximum

- **WHEN** a response body is 2 MiB and its maximum is 1 MiB
- **THEN** the request fails and nothing is cached

#### Scenario: Lying Content-Length

- **WHEN** a response declares `Content-Length: 100` and sends 2 MiB, with a maximum of 1 MiB
- **THEN** the request fails before 2 MiB has been received

#### Scenario: Cached under a larger maximum

- **WHEN** a 2 KiB response is cached, and the same URL is requested with a maximum of 1 KiB
- **THEN** the request fails

#### Scenario: File download over the maximum

- **WHEN** a file download sends more than its maximum
- **THEN** no destination file and no temporary file exist afterwards

### Requirement: Unchanged responses are not downloaded again

When an expired entry has an `ETag`, the request SHALL carry it in `If-None-Match`, only to the host that sent it. A 304 response SHALL make the entry as fresh as a new one, and the entry SHALL be returned as the response. A file download SHALL do the same when the destination file is exactly as an earlier download of that URL left it, and a 304 SHALL set the file's modification time to now. A 304 SHALL NOT be returned to the caller.

#### Scenario: Response unchanged

- **WHEN** an expired entry with an `ETag` is requested and the host responds with 304
- **THEN** the caller receives the stored response with its original status and body
- **AND** requesting it again makes no network request

#### Scenario: Response changed

- **WHEN** an expired entry with an `ETag` is requested and the host responds with 200
- **THEN** the caller receives the new response and it replaces the entry

#### Scenario: File unchanged

- **WHEN** a file is downloaded to a path that holds the same file from an earlier download and the host responds with 304
- **THEN** the download succeeds, the file's contents are the same and its modification time is now

#### Scenario: File missing or altered

- **WHEN** a file was downloaded and has since been deleted or altered, and is downloaded again
- **THEN** the request has no `If-None-Match` header

#### Scenario: Behind a redirect

- **WHEN** a response came from a second host after a redirect, has expired, and is requested again
- **THEN** the second host receives the `ETag` and the first does not

### Requirement: Stored responses are used when a host's request limit is reached

When a host refuses a request because its request limit is reached, and an entry for the URL exists, the entry SHALL be returned whatever its age, and a WARN SHALL give the URL and the entry's age. The entry SHALL stay expired. The refusals are HTTP 429, and HTTP 403 with either `X-RateLimit-Remaining: 0` or `Retry-After`. An entry SHALL NOT be used this way for any other failure.

#### Scenario: Limit reached

- **WHEN** an expired entry is requested and the host responds with 403 and `X-RateLimit-Remaining: 0`
- **THEN** the caller receives the stored response and a WARN is logged

#### Scenario: Limit reached with nothing stored

- **WHEN** a URL with no entry is requested and the host responds with 429
- **THEN** the caller receives the 429

#### Scenario: Another failure

- **WHEN** an expired entry is requested and the host responds with 404
- **THEN** the caller receives the 404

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

### Requirement: Clearing the cache

The application SHALL be able to delete every entry in the HTTP cache. Files outside the cache directory SHALL NOT be touched. An entry that cannot be deleted SHALL be reported and SHALL NOT stop the others.

#### Scenario: Cleared

- **WHEN** a URL was fetched 10 minutes ago, the cache is cleared, and the URL is requested again
- **THEN** a network request without `If-None-Match` is made
