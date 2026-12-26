# Security review: strongbox 8

The work that remains from the security review of 2026-12-20.

The review's findings (`F`) and decisions (`D`) were addressed by the OpenSpec changes C1 to C5,
archived under `openspec/changes/archive/2026-12-20-*`. The archived changes refer to them by
identifier; the full text of the review is in commit `9116be6`. The residual findings from
verifying those changes have since been fixed or shown not to occur.
The policy is recorded in `docs/ADR/001--security.md`.

Identifiers are stable:

- `F` findings
- `X` deferred work

## Threat model

Two entry points for hostile input:

1. remote data: catalogues, host API responses (GitHub, GitLab, WoWInterface),
   `release.json` files, `.toc` blobs fetched from hosts, and the zips themselves.
2. addons on disk: `.toc` files, `.strongbox.json` (nfo) files and directory and file names,
   whether installed by strongbox, copied in by hand or edited by the user.

A catalogue only passes on content. It may be honest, but its labels and descriptions were
written by addon authors, and they are untrusted.

## Accepted risks

### F8 low, by design: a zip can replace other addons' directories

`install.go:134-139`. Addons bundle other addons, sometimes at other versions, so the
overwrite is intended. The overwrite is recorded so the replaced addons can be installed
again later. The effect stays inside WoW. See X3.

### A path can change between validation and use

Validators check a path when it is given. This cannot be prevented in general. Extraction,
where it matters, is confined to the addons dir with `os.Root` and refuses symbolic links.

### Windows loads Tcl/Tk from beside the program

`atk` loads `tcl86t.dll` and `tk86t.dll` by name, so Windows looks in the program's own directory
first. A hostile copy there, such as in a downloads directory, would be used. This is normal for
Windows programs, and Windows support is best-effort. Decided 2026-12-26.

### The addons directory may be a symbolic link

Users keep addons directories on other drives and link to them.

### Unicode normalisation

Two zip entry names that differ only in Unicode normalisation are not detected as a
collision. macOS treats them as one name. macOS is not a release target, and detection
needs `golang.org/x/text`.

## Deferred

These need an OpenSpec change each, on their own branch.

### X1 catalogue signing

- Catalogue signing is wanted. The user catalogue is local and cannot be signed; it is
  validated on read with the same strict schema as any catalogue.
- An ed25519 key held in the CI secrets of the catalogue builder, with the public key built
  into strongbox and checked with `crypto/ed25519`.
- Still open: user-added catalogue locations, key rotation, and what happens when the
  signature check fails.

### X2 option "large addon downloads"

- Off by default. When on, the cap rises from 50 MiB to 150 MiB, covering the 99th
  percentile by addon count. See "Size data".
- Addons over 150 MiB need a confirmation.
- A per-addon override with confirmation.

### X3 install through a temporary directory

- As layday/instawow does: unzip to a temporary directory, analyse, ask for confirmation,
  then replace, with rollback.
- Would also improve restoring the addons a bundle overwrote (F8).

### X4 install but disable

- Quarantine an addon, for example in `./disabled/<id>`, until the user confirms it.
- Includes deciding whether to refuse zips containing executables (`.exe`, `.dll`, `.so`,
  `.sh`, `.bat`, `.ps1`).

### X5 recovery from an invalid nfo file

An addon whose nfo file is invalid is ignored, and every operation that changes the file is
refused: remove, ignore, pin, stop ignoring, and a zip install over it. Strongbox does not
delete the file, so the user must remove it by hand. Strongbox has no recovery path for it.

### X6 signed releases

Releases have sha256 files, published beside the binaries. They detect a damaged download, not a
replaced one: whoever can replace a binary can replace its sha256.

## Size data

Source: `github-wow-addon-catalogue--fix-weakness/addons.json`, 4,713 GitHub addons, 4,553
with sizes. The sizes are download (compressed) sizes; WoWInterface and GitLab are not
covered.

| percentile | largest flavour per addon | per addon and flavour |
|---|---|---|
| p50 | 0.12 MiB | 0.14 MiB |
| p80 | 0.86 MiB | 0.93 MiB |
| p95 | 13.55 MiB | 15.10 MiB |
| p99 | 118.15 MiB | 72.69 MiB |
| p99.9 | 750.35 MiB | 521.73 MiB |
| max | 1,289.53 MiB | 1,289.53 MiB |

The tail is voice and audio packs, which barely compress. Weighted by downloads, the 50 MiB
cap covers 99.0% of downloads; 83 of 4,553 GitHub addons are over it.
