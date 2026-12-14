# WorkBench

**WorkBench** is a free, open-source, native, lightweight, cross-platform local development environment manager built in **Go**. It serves as a modern alternative to Laragon, XAMPP, and WAMP.

---

## Key Features

- **Go Core Engine**: The service, runtime, package, database and CLI layers are pure Go with no external runtime and no web technology. The native desktop GUI is built with [Gio](https://gioui.org) (`gioui.org`).
- **Native Desktop GUI**: `cmd/workbench-gui` builds the Gio desktop application (`internal/gui`). Windows builds need no C toolchain; Linux and macOS builds link against the system GUI libraries.
- **Service Management**: Easily start, stop, restart, and inspect local web services (Apache HTTP Server, MariaDB).
- **PHP Version Switching**: Install and switch seamlessly between multiple PHP versions (`8.1`, `8.2`, `8.3`, etc.). Apache automatically updates its module bindings when switching PHP versions.
- **Bundled Package Catalog**: Install verified Apache, MariaDB, PHP, Node.js, Python, Mailpit, and phpMyAdmin builds with checksum validation — no manual downloads needed.
- **ZIP Package Installer**: Extract and register Apache, MariaDB, and PHP runtimes directly from local ZIP archives (`bin/<service>/<version>/`).
- **Engine-First Architecture**: A decoupled, headless core engine shared by the native GUI (`workbench`) and the CLI (`workbench-cli`).

---

## Directory Structure

```text
WorkBench/
├── .github/           # CI and release workflows
├── active/            # Active runtime pointers (e.g. active/php)
├── bin/               # Service and runtime binaries
│   ├── apache/        # Installed Apache versions (e.g. bin/apache/2.4.63)
│   ├── mariadb/       # Installed MariaDB versions (e.g. bin/mariadb/11.7.2)
│   └── php/           # Installed PHP versions (e.g. bin/php/8.3.30)
├── build/             # Local build output (workbench.exe, workbench-cli.exe)
├── cache/             # Download and ZIP extraction cache
├── cmd/               # Binary entry points
│   ├── workbench-gui/ # Native Gio desktop GUI (built as workbench)
│   └── workbench-cli/ # CLI (built as workbench-cli)
├── data/              # Persistent service data (MariaDB data files)
├── etc/               # Generated config files (etc/apache/httpd.conf, etc/php/php.ini)
├── internal/          # Core engine, CLI handlers and Gio GUI
│   ├── app/           # Application state coordinator
│   ├── cli/           # CLI command handlers
│   ├── config/        # Configuration manager & writer
│   ├── core/          # Service & runtime managers
│   ├── database/      # Embedded SQLite database
│   ├── filesystem/    # Directory path manager & archive extractor
│   ├── gui/           # Gio desktop GUI (pages, widgets, theme)
│   ├── package/       # Package catalog, installer & ZIP extractor
│   ├── process/       # Cross-platform process manager
│   ├── project/       # Local web project manager
│   ├── service/       # Apache and MariaDB service drivers
│   └── version/       # Build-time version metadata
├── logs/              # Log files (apache/, php/, mariadb/)
├── pkg/               # Shared models and events
├── resources/         # Icons and manifests
├── scripts/           # Cross-platform Go build helper
└── www/               # Web root directory for your local projects
```

The design and specification documents (`ARCHITECTURE.md`, `SPEC.md`,
`DECISIONS.md`, `ROADMAP.md`, `CLI.md`, `CHANGELOG.md`) live at the repository
root; there is no `docs/` directory.

---

## Building from Source

### Prerequisites
- **Go 1.26.5 or newer** (the version declared in `go.mod`).
- On Linux, CGO plus the GUI development headers: `libgl1-mesa-dev`,
  `libegl1-mesa-dev`, `libx11-dev`, `libxkbcommon-dev`,
  `libxkbcommon-x11-dev`, `libwayland-dev`, `libgtk-3-dev` and `pkg-config`.
- On macOS, the Xcode command line tools (CGO is required by the GUI).
- Windows GUI builds work with `CGO_ENABLED=0`; the CLI is pure Go on every
  platform.

### Build Executables

The cross-platform build helper works identically on Windows, macOS and Linux:

```bash
# Build build/workbench(.exe) and build/workbench-cli(.exe) with version metadata
go run ./scripts build

# Build a specific version
go run ./scripts build -version 0.3.0-beta.1

# Run tests, vet and formatting
go run ./scripts test
go run ./scripts vet
go run ./scripts fmt
```

A thin `Makefile` wraps the same commands (`make build`, `make test`, ...).

### Version Information

Every binary embeds its version, commit, build date and build type through
`internal/version`:

```bash
workbench version
workbench --version
go run ./scripts version
```

### Run Tests

```bash
go test ./...
```

### Releases

Releases are built by GoReleaser on a native runner for each platform so the
CGO-based GUI links against the correct system libraries:

| Config                    | Platform          |
| ------------------------- | ----------------- |
| `.goreleaser.yaml`        | Windows (amd64/arm64) |
| `.goreleaser.linux.yaml`  | Linux (amd64)     |
| `.goreleaser.darwin.yaml` | macOS (amd64/arm64) |

Pushing a `v*` tag runs `.github/workflows/release.yml`, which builds ZIP
archives per platform, writes a combined `checksums.txt` (SHA-256) and creates a
draft GitHub Release. See [CHANGELOG.md](CHANGELOG.md) for release history.

To build the archives for the current platform locally:

```bash
goreleaser release --clean --skip=publish --config .goreleaser.yaml
```

---

## CLI Command Reference & Usage

WorkBench provides a fast and intuitive command-line interface. `workbench-cli` exposes the full command set; the GUI binary also answers `workbench version` / `workbench --version` so build metadata is always available.

### 1. Environment Status

Displays the current running status of Apache, MariaDB, and the active PHP version.

```bash
workbench status
```

**Example Output:**
```text
Apache      Running
MariaDB     Stopped
PHP         8.3.30
```

---

### 2. Service Management

Control background web services:

```bash
# Start a service
workbench start apache
workbench start mariadb

# Stop a service
workbench stop apache
workbench stop mariadb

# Restart a service
workbench restart apache
workbench restart mariadb
```

---

### 3. PHP Version Management

List, inspect, and switch active PHP runtimes:

```bash
# List all installed PHP versions
workbench php list

# Show currently active PHP version
workbench php current

# Switch active PHP version
workbench php use 8.3.30
```

*Note: Switching PHP versions automatically updates the Apache web server configuration and restarts Apache if it is currently running.*

---

### 4. Package Installation (Catalog & ZIP)

WorkBench ships with a bundled package catalog (name, version, platform, download URL, SHA-256). Catalog installs are verified before extraction, so no manual download is required:

```bash
# List packages available for this platform
workbench packages list
workbench packages list php

# Install a specific catalog version
workbench install php 8.3.37
workbench install apache 2.4.72
workbench install mariadb 11.7.2
```

The beta catalog is compiled into the binary and works offline once the package download itself is reachable. On platforms without catalog entries, use the ZIP flow below.

Install new versions of Apache, MariaDB, or PHP directly from ZIP archives:

```bash
# Install Apache from ZIP
workbench install apache C:\Downloads\httpd-2.4.63-win64-VS17.zip

# Install MariaDB from ZIP
workbench install mariadb C:\Downloads\mariadb-11.7.2-winx64.zip

# Install PHP from ZIP
workbench install php C:\Downloads\php-8.3.30-Win32-vs16-x64.zip
```

*(You can also use the `-install` flag format: `workbench -install php <path_to_zip>`)*

#### What Happens During Installation:
1. **Download & Verify** (catalog only): The archive is downloaded to `cache/downloads/` and its SHA-256 must match the catalog entry.
2. **Extraction**: Archives are safely extracted into a unique temporary folder under `cache/extract/`.
3. **Directory Unwrapping**: Top-level single subfolders (e.g. `Apache24/`, `mariadb-11.7.2-winx64/`) are automatically unwrapped.
4. **Validation**: Required executables (e.g. `httpd.exe`, `php.exe`, `mariadbd.exe`) are checked before anything is installed.
5. **Version Detection**: For ZIP installs, the version is extracted from the file/folder name; catalog installs use the manifest version.
6. **File Placement**: Runtime files are moved directly into `bin/<service>/<version>/`.
7. **Initial Setup**: Auto-generates default configuration files (`php.ini`, log folders, data directories).

---

### 5. Local Project Management & Framework Scanning

Discover and manage local web projects inside `www/` or external custom directories with auto framework detection (`laravel`, `php`, `node`, `python`, `go`, `generic`):

```bash
# Scan www/ web root for local projects
workbench project scan

# List all tracked projects
workbench project list

# Register a custom project location outside www/
workbench project add C:\Projects\my-laravel-app

# Unregister a project
workbench project remove C:\Projects\my-laravel-app
```


---

## Documentation

Project documents live at the repository root:

- [CLI.md](CLI.md) — CLI reference
- [ARCHITECTURE.md](ARCHITECTURE.md) — core system architecture
- [SPEC.md](SPEC.md) — product specification
- [ROADMAP.md](ROADMAP.md) — implementation roadmap
- [DECISIONS.md](DECISIONS.md) — Architecture Decision Records (ADRs)
- [CHANGELOG.md](CHANGELOG.md) — release history
- [CONTRIBUTING.md](CONTRIBUTING.md) — contribution guide

---

## License

WorkBench is licensed under the [GPL-3.0 License](LICENSE).
