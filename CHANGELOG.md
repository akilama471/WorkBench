# Changelog

All notable changes to WorkBench are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0-beta.2] - 2026-12-14

### Added

- Bundled, checksum-verified package catalog with Apache, MariaDB, MySQL, PHP,
  Node.js, Python, Mailpit and phpMyAdmin builds for Windows.
- `workbench packages list [service]` and `workbench install <service> <version>`
  catalog commands.
- "Available packages" section on the GUI install page.
- Native CI matrix (Linux, macOS, Windows) running build, vet and race tests.
- Per-platform GoReleaser configuration producing ZIP archives and a combined
  SHA-256 checksum file for published releases.
- `workbench version` / `workbench --version` now answer from the GUI binary too,
  before elevation or GUI startup.
- Friendly VC++ Redistributable diagnostics when a Windows service fails to
  start or does not become ready in time.

### Changed

- Catalog installs and local ZIP installs now share one installation path that
  extracts into a unique temporary directory before an atomic move into
  `bin/<service>/<version>/`.
- Downloads are verified against the catalog SHA-256 before extraction.

### Fixed

- Windows service and auto-start code is now build-tagged, so the CLI builds on
  Linux and macOS instead of pulling in `golang.org/x/sys/windows`.
- Concurrent or repeated package installs can no longer rename a shared
  extraction directory or leave a partially populated install target.

## [0.2.0-beta.1] - 2026-12-13

### Added

- Cross-platform build helper: `go run ./scripts build|test|vet|fmt|clean|version`
  with a thin `Makefile` wrapper.
- Build-time version metadata in `internal/version` and the `workbench version`
  command.

## [0.1.0-beta.1] - 2026-12-13

### Added

- Initial beta: native Gio desktop GUI, CLI, Apache and MariaDB service
  management, PHP runtime discovery and switching, SQLite persistence, local
  project management, virtual sites and local SSL certificates.

[Unreleased]: https://github.com/akilama471/WorkBench/compare/v0.2.0-beta.2...HEAD
[0.2.0-beta.2]: https://github.com/akilama471/WorkBench/compare/v0.2.0-beta.1...v0.2.0-beta.2
[0.2.0-beta.1]: https://github.com/akilama471/WorkBench/compare/v0.1.0-beta.1...v0.2.0-beta.1
[0.1.0-beta.1]: https://github.com/akilama471/WorkBench/releases/tag/v0.1.0-beta.1
