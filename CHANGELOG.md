# Changelog

## v0.2.1

- Fixed false PDF diff highlights when unchanged text wraps, splits into different blocks, or moves across pages. Continuation-only pages no longer get a `PAGE ADDED` or `PAGE DELETED` label; genuine edits and page changes still appear.
- Reduced memory use on large PDFs by extracting and processing pages incrementally.
- Added Homebrew and Scoop installation manifests.

[Full changelog](https://github.com/alberto-cerato/difolio/compare/v0.2.0...v0.2.1)
