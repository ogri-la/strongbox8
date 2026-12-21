# bw/network-egress Specification

## Purpose
Limits where boardwalk's HTTP layer can connect, so data received from one host cannot send the application to another host, and so credentials only ever reach the host they belong to.

## Requirements

### Requirement: HTTPS to allowed hosts only

The application's HTTP requests SHALL use HTTPS and SHALL go only to hosts on the application's allow-list. The allow-list is the set of host names registered by the application and its providers, matched exactly and case-insensitively. A request for any other host, over any other scheme, or with user information in its URL, SHALL fail with an error naming the URL and the reason, without opening a connection. This SHALL apply to cached and uncached requests, and to file downloads.

#### Scenario: Allowed host

- **WHEN** `api.github.com` is allowed and `https://api.github.com/repos/a/b/releases` is requested
- **THEN** the request is made

#### Scenario: Host not allowed

- **WHEN** `https://192.168.1.1/admin` is requested
- **THEN** the request fails without a connection being made

#### Scenario: Plain HTTP

- **WHEN** `api.github.com` is allowed and `http://api.github.com/repos/a/b/releases` is requested
- **THEN** the request fails without a connection being made

#### Scenario: Port other than 443

- **WHEN** `api.github.com` is allowed and `https://api.github.com:8443/repos/a/b/releases` is requested
- **THEN** the request fails without a connection being made

#### Scenario: Cached entry for a host no longer allowed

- **WHEN** a response for a URL was cached and that URL's host is no longer allowed
- **THEN** requesting the URL fails and the cached response is not used

### Requirement: Redirects stay within the allow-list

A redirect SHALL be followed only when its target uses HTTPS and its host is allowed. At most 10 redirects SHALL be followed for one request. Only the `Accept` and `User-Agent` headers SHALL be carried to the next request; any other header the caller set SHALL NOT be.

#### Scenario: Redirect to a disallowed host

- **WHEN** an allowed host redirects to `https://example.org/file.zip`
- **THEN** the request fails and `example.org` is not contacted

#### Scenario: Redirect to plain HTTP

- **WHEN** an allowed host redirects to `http://` on an allowed host
- **THEN** the request fails

#### Scenario: Redirect loop

- **WHEN** a request is redirected 11 times
- **THEN** the request fails

#### Scenario: Cached response for a redirect host no longer allowed

- **WHEN** a redirected response was cached and a host it was redirected through is no longer allowed
- **THEN** the cached response is not used, and the request is made again

#### Scenario: Caller headers not carried

- **WHEN** a request with the header `X-Custom: 1` is redirected
- **THEN** the redirected request does not carry `X-Custom`

### Requirement: Credentials are attached per host

A credential SHALL be registered for exactly one host, once, when the application starts. It SHALL be added by the HTTP layer only to HTTPS requests for that host, including each redirect hop to that host, and SHALL NOT be sent to any other host. Credentials SHALL NOT be stored in application state, written to disk or logged.

#### Scenario: Credential on its host

- **WHEN** a credential is registered for `api.github.com` and `https://api.github.com/repos/a/b/releases` is requested
- **THEN** the request carries the credential

#### Scenario: Redirect to another host

- **WHEN** a request to `api.github.com` is redirected to `release-assets.githubusercontent.com`
- **THEN** the redirected request carries no credential

#### Scenario: Credential not logged

- **WHEN** requests are made with logging at DEBUG level
- **THEN** no log line contains the credential
