# Changelog

All notable changes to MarkView are recorded here. Earlier releases are
described on the [GitHub Releases page](https://github.com/sbj-ee/markview/releases).

## [Unreleased]

## [1.3.1] - 2026-12-31

### Changed

- The universal macOS app and DMG are signed with an Apple Developer ID
  certificate and notarized and stapled before release. The release workflow
  fails without publishing if any required Apple signing secret is missing.
  The minisign-signed `SHA256SUMS` and the updater are unchanged.

## [1.3.0] - 2026-11-29

### Changed

- Presentation mode is rebuilt. It opens full screen in its own window and
  renders slides with MarkView's own renderer, so code highlighting, tables,
  images and the current colour theme all carry over. Text is large and
  zoomable (+/−/0), slides are centred, and a progress bar shows position.
  Navigate with ←/→, Space, PgUp/PgDn, Home/End; F toggles full screen; Esc
  exits. Slides split on `---`, `***` or `___` but no longer on separators
  inside code fences, and YAML front matter is skipped. Unsaved edits are
  presented.
- Table header rows use a soft tint of the theme's primary colour with bold
  text and an accent rule, replacing orange text on a bright primary
  background. Header text keeps at least 4.5:1 contrast in all 11 themes.

### Fixed

- Headings were invisible in the Light theme (no heading colours defined).

## [1.2.1] - 2026-11-27

### Fixed

- Toolbar icons respond on the first click. The hover tooltip was a Fyne
  PopUp covering the whole window, so a click only dismissed the tooltip
  and the button never ran its action (often several clicks were needed,
  especially on macOS).

## [1.2.0] - 2026-11-21

### Fixed

- Paragraphs no longer run off the right side of the preview. A wide code
  block, table or image used to widen the whole page, so all text wrapped
  at that width. Code blocks, math and Mermaid blocks now wrap; tables shrink
  their columns and images scale down to fit; the preview has a right margin
  so text isn't drawn under the scrollbar.

### Changed

- Updates now work like zterminal's and ztodo's:
  - macOS replaces the running MarkView.app in place (mount the verified DMG
    read-only, `ditto` the app alongside, swap; the old bundle is restored if
    the swap fails) instead of opening the DMG for a manual drag.
  - After installing, MarkView offers **Restart Now** and reopens the current
    file, warning first if there are unsaved changes.
  - The signature must be for this release: `SHA256SUMS` must be signed with
    the comment `markview vX.Y.Z SHA256SUMS`, so an older release's signature
    can't be replayed under a newer tag.
  - Downloads come only from the release's exact GitHub URLs and follow
    redirects only to GitHub's release-asset hosts.
  - The installer gets a private copy of the package, re-checked against the
    signed SHA-256 just before install.
  - On Linux, a MarkView not installed from the .deb (`/usr/bin/markview`)
    no longer runs `apt`; it keeps the verified package and says where it is.

## [1.1.0] - 2026-10-29

### Added

- **Help > Check for Updates…** now installs updates, following zwriter's
  flow: it downloads the release's `SHA256SUMS` and `SHA256SUMS.minisig`,
  verifies the minisign signature against the public key built into
  MarkView, downloads the package and checks its SHA-256, then installs the
  .deb with `pkexec apt install` (Linux) or opens the .dmg (macOS).
- **Help > Check for Updates at Startup** toggle (on by default; at most one
  quiet check a day).
- "Skip This Version" now works (the button was never shown before).
- Releases publish a minisign-signed `SHA256SUMS` next to the packages.

### Changed

- Previously "Download" only opened the .dmg link in a browser, with no
  signature check.
