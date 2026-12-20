# Security

* *date: 2026-12-20*
* *status: proposed*

## Context

Strongbox reads a lot of content it cannot verify. It downloads catalogues, queries the GitHub, GitLab and WoWInterface APIs, downloads and unzips addon archives, and reads the `.toc` and nfo files inside installed addon directories. All of this comes from the internet or from files that users and addon authors can change. Strongbox 8 is a Go rewrite and shows text through Tcl/Tk, using the project's own fork of `visualfc/atk`. That gives untrusted input more places to cause harm than it had in Strongbox 7.

A security review of Strongbox 8 found these problems:
- catalogue and addon text was put into Tcl scripts without escaping, which let it run commands
- text that was not valid UTF-8 reached Tcl
- the `Authorization` header and other headers were preserved when a request was redirected to another host
- addon archives could be downloaded from any host, over plain HTTP
- downloads and archives had no size limits
- extraction followed symbolic links and kept file modes as the archive recorded them
- nfo and user catalogue data were read less strictly than remote data
- the GitHub token could be written to the HTTP cache

## Decision

An adoption of a secure-by-default policy that will affect all settings and program behaviour, old and new.

An adoption of a list of security issues that are known and have been 'risk accepted' and _why_.

### Code review

Each release - major, minor or patch - must go through an automated security check before release.

### Dependencies

Dependencies with HIGH or CRITICAL security vulnerabilities warrant a bump and a patch release of Strongbox.

Dependencies that are no longer maintained must be vendored and maintained or replaced.

Third party dependencies will be minimised.

### Data

Network egress will be strictly limited to known hosts. This ties in neatly with our model of supported providers.

Data generated and produced by Strongbox, such as catalogues or exports, will be cryptographically signed to ensure authenticity.

Installed addons will have their files made safe.

Unsafe operations will either be refused or require a policy override from the user. Examples include downloading very large or suspiciously compressed zip files, disabling installed addons that don't look like addons.

## Rationale

While the individual findings listed in the context were addressed through comprehensive changes, we now live in a time where exploiting applications, especially applications where source code is available, is trivial. Fortunately, security auditing and hardening is also much easier and it would be _unethical_ to _knowingly_ release an application that put its users at risk. There is nuance, of course, even exceptions to the rule (see 'risk acceptance'), but we have the tools and we have the automation.

## Consequences
Major version 8 may see breaking changes to settings and behaviour to make it more secure by default. These will be documented.

Future features will be considered through a security focused lens.

## Alternatives Considered
Simply doing the bare minimum would be enough for most users:

* A large portion of the installation base is through Flatpak via Flathub and Flatpak already provides a controlled environment for applications to run that would prevent the most egregious damage from an insecure Strongbox.

* Strongbox is free software and offers no guarantees, especially none around being secure software.

